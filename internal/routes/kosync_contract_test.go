package routes_test

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"novelhub/internal/controllers"
	"novelhub/internal/dtos/response"
	"novelhub/internal/gen/sqlc"
	"novelhub/internal/middlewares"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/internal/routes"
	"novelhub/internal/services"
	"novelhub/pkg/cache"
	"novelhub/pkg/constants"
	"novelhub/pkg/database"
	"novelhub/pkg/ebookparse"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/kosync"
)

type kosyncHarness struct {
	app             *fiber.App
	db              *sql.DB
	bookRepo        repositories.BookDBRepository
	permissionCache services.PermissionCache
	jwtSecret       string
	userID          string
	libID           string
}

func setupKosyncHarness(t *testing.T) *kosyncHarness {
	t.Helper()
	secret := "kosync-jwt-secret-key-1234567890"
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("JWT_REFRESH_SECRET", "kosync-refresh-secret-1234567890")
	t.Setenv("DB_ENCRYPTION_KEY", "kosync-contract-encryption-key!!")

	tempDir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(tempDir, "kosync_routes.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.ApplySchema(db); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	userID := uuid.Must(uuid.NewV7()).String()
	bannedID := uuid.Must(uuid.NewV7()).String()
	nosyncID := uuid.Must(uuid.NewV7()).String()
	libID := uuid.Must(uuid.NewV7()).String()

	if _, err := db.Exec(`INSERT INTO users (id, email, full_name, password_hash) VALUES (?, 'ko@example.com', 'KO User', 'hash')`, userID); err != nil {
		t.Fatalf("insert user-1: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE name = 'USER' LIMIT 1`, userID); err != nil {
		t.Fatalf("assign USER role: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO users (id, email, full_name, password_hash) VALUES (?, 'banned@example.com', 'Banned', 'hash')`, bannedID); err != nil {
		t.Fatalf("insert banned-1: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE name = 'BANNED' LIMIT 1`, bannedID); err != nil {
		t.Fatalf("assign BANNED role: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO users (id, email, full_name, password_hash) VALUES (?, 'nosync@example.com', 'No Sync', 'hash')`, nosyncID); err != nil {
		t.Fatalf("insert nosync-1: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO roles (id, name, description) VALUES ('role-nosync', 'NOSYNC', 'No sync role')`); err != nil {
		t.Fatalf("insert role-nosync: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles (user_id, role_id) VALUES (?, 'role-nosync')`, nosyncID); err != nil {
		t.Fatalf("assign NOSYNC role: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO libraries (id, name) VALUES (?, 'Main Library')`, libID); err != nil {
		t.Fatalf("insert library: %v", err)
	}

	ramCache := cache.NewRamCache()
	userRepo := repositories.NewUserRepository(db, ramCache)
	roleRepo := repositories.NewRoleRepository(db, ramCache)
	bookRepo := repositories.NewBookDBRepository(db, ramCache)
	diskRepo, err := repositories.NewBookFileRepository(tempDir)
	if err != nil {
		t.Fatalf("diskRepo: %v", err)
	}
	featureRepo := repositories.NewFeatureRepository(db, ramCache)
	settingsRepo := repositories.NewSettingsRepository(db, ramCache)
	kosyncRepo := repositories.NewKosyncRepository(db, ramCache)

	permissionCache := services.NewPermissionCache(roleRepo)
	if err := permissionCache.Reload(context.Background()); err != nil {
		t.Fatalf("reload perms: %v", err)
	}

	txManager := database.NewTxManager(db)
	settingsService := services.NewSettingsService(settingsRepo, txManager, permissionCache)
	bookService := services.NewBookService(bookRepo, featureRepo, nil, diskRepo, ebookparse.NewRegistry(), txManager, settingsService, permissionCache, nil, nil)
	featureService := services.NewFeatureService(featureRepo, bookRepo, settingsService, permissionCache, txManager)
	syncService := services.NewSyncService(featureService, bookService, bookRepo, kosyncRepo, userRepo, permissionCache)
	syncController := controllers.NewSyncController(syncService, settingsService)

	app := fiber.New()
	app.Use(middlewares.CSRFProtection())
	api := app.Group("/api")
	routes.SyncRoutes(api, syncController, kosyncRepo, userRepo, permissionCache)

	return &kosyncHarness{
		app:             app,
		db:              db,
		bookRepo:        bookRepo,
		permissionCache: permissionCache,
		jwtSecret:       secret,
		userID:          userID,
		libID:           libID,
	}
}

func (h *kosyncHarness) signToken(t *testing.T, userID string, roles []constants.RoleType, roleIDs []string) string {
	t.Helper()
	claims := &response.JWTClaims{
		UId:          userID,
		Roles:        roles,
		RoleIDs:      roleIDs,
		TokenType:    "access",
		TokenVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "novelhub",
			Subject:   userID,
			Audience:  jwt.ClaimStrings{"novelhub-access"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := tok.SignedString([]byte(h.jwtSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return s
}

func TestKosyncHTTPContract(t *testing.T) {
	h := setupKosyncHarness(t)
	ctx := context.Background()

	const docMD5 = "abcdef0123456789abcdef0123456789"
	bookID := uuid.Must(uuid.NewV7()).String()
	fileID := uuid.Must(uuid.NewV7()).String()
	if err := h.bookRepo.CreateBookWithFile(ctx, &models.BookEntity{
		ID:        bookID,
		LibraryID: h.libID,
		Title:     "Contract Novel",
		Status:    "active",
		AgeRating: "G",
	}, &sqlc.CreateBookFileParams{
		ID:          fileID,
		BookID:      bookID,
		Path:        bookID + "/novel.epub",
		Format:      "epub",
		SizeBytes:   54321,
		ModTime:     time.Now().UTC(),
		KoreaderMd5: sql.NullString{String: docMD5, Valid: true},
	}); err != nil {
		t.Fatalf("CreateBookWithFile: %v", err)
	}

	var userRoleID string
	if err := h.db.QueryRow(`SELECT id FROM roles WHERE name = 'USER' LIMIT 1`).Scan(&userRoleID); err != nil {
		t.Fatalf("query USER role id: %v", err)
	}
	userToken := h.signToken(t, h.userID, []constants.RoleType{constants.RoleTypeUser}, []string{userRoleID})

	// 1. Browser setup provisions credentials.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader-setup", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	resp, err := h.app.Test(req)
	if err != nil {
		t.Fatalf("setup GET failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 setup, got %d: %s", resp.StatusCode, body)
	}
	var setupWrap struct {
		Status bool                         `json:"status"`
		Data   response.KosyncSetupResponse `json:"data"`
	}
	if err := jsonx.Unmarshal(body, &setupWrap); err != nil {
		t.Fatalf("unmarshal setup: %v", err)
	}
	username := setupWrap.Data.Username
	authKey := kosync.KeyMD5(setupWrap.Data.SyncKey)

	// 1b. GET /healthcheck returns 200 {"state":"OK"} per koreader-sync-server.
	hcReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/healthcheck", nil)
	hcResp, err := h.app.Test(hcReq)
	hcBody, _ := io.ReadAll(hcResp.Body)
	if err != nil || hcResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 /healthcheck, err=%v status=%d body=%s", err, hcResp.StatusCode, hcBody)
	}
	var hcMap map[string]any
	if err := jsonx.Unmarshal(hcBody, &hcMap); err != nil || hcMap["state"] != "OK" {
		t.Fatalf("expected {\"state\":\"OK\"}, got %s", hcBody)
	}

	// 2. POST /users/create returns 402 + code 2005 (registration disabled per api.json & errors.lua).
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/sync/koreader/users/create", bytes.NewBufferString(`{"username":"x","password":"y"}`))
	regReq.Header.Set("Content-Type", "application/json")
	regResp, err := h.app.Test(regReq)
	regBody, _ := io.ReadAll(regResp.Body)
	if err != nil || regResp.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("expected 402 on /users/create, got %v / %d: %s", err, regResp.StatusCode, regBody)
	}
	var regErr map[string]any
	if err := jsonx.Unmarshal(regBody, &regErr); err != nil || regErr["code"] != float64(2005) {
		t.Fatalf("expected error code 2005 on /users/create, got %s", regBody)
	}

	// 3. GET /users/auth returns 200 {"authorized":"OK"}, and 401 {"code":2001,"message":"Unauthorized"} on failure.
	authReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	authReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	authReq.Header.Set("x-auth-user", username)
	authReq.Header.Set("x-auth-key", authKey)
	authResp, err := h.app.Test(authReq)
	authBody, _ := io.ReadAll(authResp.Body)
	if err != nil || authResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /users/auth, err=%v status=%d body=%s", err, authResp.StatusCode, authBody)
	}
	var authMap map[string]any
	if err := jsonx.Unmarshal(authBody, &authMap); err != nil || authMap["authorized"] != "OK" {
		t.Fatalf("expected {\"authorized\":\"OK\"}, got %s", authBody)
	}

	badAuthReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	badAuthReq.Header.Set("x-auth-user", username)
	badAuthReq.Header.Set("x-auth-key", "00000000000000000000000000000000")
	badAuthResp, _ := h.app.Test(badAuthReq)
	badAuthBody, _ := io.ReadAll(badAuthResp.Body)
	var badAuthMap map[string]any
	if badAuthResp.StatusCode != http.StatusUnauthorized || jsonx.Unmarshal(badAuthBody, &badAuthMap) != nil || badAuthMap["code"] != float64(2001) {
		t.Fatalf("expected 401 with code 2001 on wrong auth key, got %d: %s", badAuthResp.StatusCode, badAuthBody)
	}

	// 4. GET /syncs/progress/:document returns 200 {} before first push.
	getEmptyReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/syncs/progress/"+docMD5, nil)
	getEmptyReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	getEmptyReq.Header.Set("x-auth-user", username)
	getEmptyReq.Header.Set("x-auth-key", authKey)
	getEmptyResp, _ := h.app.Test(getEmptyReq)
	emptyBody, _ := io.ReadAll(getEmptyResp.Body)
	if getEmptyResp.StatusCode != http.StatusOK || string(bytes.TrimSpace(emptyBody)) != "{}" {
		t.Fatalf("expected 200 {}, got %d: %s", getEmptyResp.StatusCode, emptyBody)
	}

	// 4b. PUT /syncs/progress missing document returns 403 code 2004 per errors.lua.
	missingDocReq := httptest.NewRequest(http.MethodPut, "/api/v1/sync/koreader/syncs/progress", bytes.NewBufferString(`{"progress":"10","percentage":0.1,"device":"Kindle"}`))
	missingDocReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	missingDocReq.Header.Set("Content-Type", "application/json")
	missingDocReq.Header.Set("x-auth-user", username)
	missingDocReq.Header.Set("x-auth-key", authKey)
	missingDocResp, _ := h.app.Test(missingDocReq)
	missingDocBody, _ := io.ReadAll(missingDocResp.Body)
	var missingDocMap map[string]any
	if missingDocResp.StatusCode != http.StatusForbidden || jsonx.Unmarshal(missingDocBody, &missingDocMap) != nil || missingDocMap["code"] != float64(2004) {
		t.Fatalf("expected 403 code 2004 on missing document, got %d: %s", missingDocResp.StatusCode, missingDocBody)
	}

	// 5. PUT /syncs/progress (no CSRF token required; KOSyncClient.lua payload including optional metadata).
	payload := `{"document":"` + docMD5 + `","metadata":{"filename":"novel.epub","title":"Contract Novel","authors":"Author"},"progress":"/body/DocFragment[2]/body/p[5]/text().12","percentage":0.42,"device":"Kindle Oasis","device_id":"oasis-01"}`
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/sync/koreader/syncs/progress", bytes.NewBufferString(payload))
	putReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("x-auth-user", username)
	putReq.Header.Set("x-auth-key", authKey)
	putResp, err := h.app.Test(putReq)
	putBody, _ := io.ReadAll(putResp.Body)
	if err != nil || putResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 PUT progress, err=%v status=%d body=%s", err, putResp.StatusCode, putBody)
	}

	// 6. GET /syncs/progress/:document returns saved XPointer, percentage, device, device_id.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/syncs/progress/"+docMD5, nil)
	getReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	getReq.Header.Set("x-auth-user", username)
	getReq.Header.Set("x-auth-key", authKey)
	getResp, _ := h.app.Test(getReq)
	getBody, _ := io.ReadAll(getResp.Body)
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 GET progress, got %d: %s", getResp.StatusCode, getBody)
	}
	var got map[string]any
	if err := jsonx.Unmarshal(getBody, &got); err != nil {
		t.Fatalf("unmarshal progress: %v", err)
	}
	if got["progress"] != "/body/DocFragment[2]/body/p[5]/text().12" || got["percentage"] != 0.42 || got["device_id"] != "oasis-01" {
		t.Fatalf("unexpected progress response: %#v", got)
	}

	// 6b. Upstream syncs_controller_spec behavior: omit device_id when absent, and latest write wins even if percentage decreases.
	const docNoDeviceID = "11112222333344445555666677778888"
	for _, step := range []string{
		`{"document":"` + docNoDeviceID + `","progress":"56","percentage":0.32,"device":"my kpw"}`,
		`{"document":"` + docNoDeviceID + `","progress":"36","percentage":0.22,"device":"my pb"}`,
	} {
		reqStep := httptest.NewRequest(http.MethodPut, "/api/v1/sync/koreader/syncs/progress", bytes.NewBufferString(step))
		reqStep.Header.Set("Accept", "application/vnd.koreader.v1+json")
		reqStep.Header.Set("Content-Type", "application/json")
		reqStep.Header.Set("x-auth-user", username)
		reqStep.Header.Set("x-auth-key", authKey)
		respStep, _ := h.app.Test(reqStep)
		if respStep.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on upstream spec step, got %d", respStep.StatusCode)
		}
	}
	getLatestReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/syncs/progress/"+docNoDeviceID, nil)
	getLatestReq.Header.Set("Accept", "application/vnd.koreader.v1+json")
	getLatestReq.Header.Set("x-auth-user", username)
	getLatestReq.Header.Set("x-auth-key", authKey)
	getLatestResp, _ := h.app.Test(getLatestReq)
	getLatestBody, _ := io.ReadAll(getLatestResp.Body)
	var latest map[string]any
	if err := jsonx.Unmarshal(getLatestBody, &latest); err != nil {
		t.Fatalf("unmarshal latest progress: %v", err)
	}
	if _, hasDeviceID := latest["device_id"]; hasDeviceID {
		t.Fatalf("expected device_id omitted when empty, got: %#v", latest)
	}
	if latest["progress"] != "36" || latest["percentage"] != 0.22 || latest["device"] != "my pb" {
		t.Fatalf("expected latest write to win even with lower percentage, got: %#v", latest)
	}

	// 7. Regenerate invalidates old x-auth-key immediately.
	regenReq := httptest.NewRequest(http.MethodPost, "/api/v1/sync/koreader-setup/regenerate", nil)
	regenReq.Header.Set("Authorization", "Bearer "+userToken)
	regenResp, _ := h.app.Test(regenReq)
	if regenResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 regenerate, got %d", regenResp.StatusCode)
	}
	var regenWrap struct {
		Status bool                         `json:"status"`
		Data   response.KosyncSetupResponse `json:"data"`
	}
	regenBody, _ := io.ReadAll(regenResp.Body)
	_ = jsonx.Unmarshal(regenBody, &regenWrap)
	newAuthKey := kosync.KeyMD5(regenWrap.Data.SyncKey)

	oldKeyReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	oldKeyReq.Header.Set("x-auth-user", username)
	oldKeyReq.Header.Set("x-auth-key", authKey)
	oldKeyResp, _ := h.app.Test(oldKeyReq)
	if oldKeyResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old key 401 after regenerate, got %d", oldKeyResp.StatusCode)
	}

	newKeyReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	newKeyReq.Header.Set("x-auth-user", username)
	newKeyReq.Header.Set("x-auth-key", newAuthKey)
	newKeyResp, _ := h.app.Test(newKeyReq)
	if newKeyResp.StatusCode != http.StatusOK {
		t.Fatalf("expected new key 200 after regenerate, got %d", newKeyResp.StatusCode)
	}

	// 8. Revoke stops sync immediately.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/sync/koreader-setup", nil)
	delReq.Header.Set("Authorization", "Bearer "+userToken)
	delResp, _ := h.app.Test(delReq)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 revoke, got %d", delResp.StatusCode)
	}
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	revokedReq.Header.Set("x-auth-user", username)
	revokedReq.Header.Set("x-auth-key", newAuthKey)
	revokedResp, _ := h.app.Test(revokedReq)
	if revokedResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoke, got %d", revokedResp.StatusCode)
	}

	// 9. Banned user is rejected with 403 even if a credential row exists.
	_, err = h.db.Exec(`INSERT INTO kosync_credentials (user_id, username, sync_key_encrypted, auth_key_md5) SELECT id, email, 'enc:v1:dummy', ? FROM users WHERE email = 'banned@example.com'`, kosync.KeyMD5("banpass"))
	if err != nil {
		t.Fatalf("insert banned cred: %v", err)
	}
	banReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	banReq.Header.Set("x-auth-user", "banned@example.com")
	banReq.Header.Set("x-auth-key", kosync.KeyMD5("banpass"))
	banResp, _ := h.app.Test(banReq)
	if banResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for banned user, got %d", banResp.StatusCode)
	}

	// 10. User lacking tracker.sync permission is rejected with 403.
	_, err = h.db.Exec(`INSERT INTO kosync_credentials (user_id, username, sync_key_encrypted, auth_key_md5) SELECT id, email, 'enc:v1:dummy', ? FROM users WHERE email = 'nosync@example.com'`, kosync.KeyMD5("nosyncpass"))
	if err != nil {
		t.Fatalf("insert nosync cred: %v", err)
	}
	nosyncReq := httptest.NewRequest(http.MethodGet, "/api/v1/sync/koreader/users/auth", nil)
	nosyncReq.Header.Set("x-auth-user", "nosync@example.com")
	nosyncReq.Header.Set("x-auth-key", kosync.KeyMD5("nosyncpass"))
	nosyncResp, _ := h.app.Test(nosyncReq)
	if nosyncResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for user without tracker.sync permission, got %d", nosyncResp.StatusCode)
	}
}
