package services

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"

	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/constants"
)

type permissionContextKey struct{}

func WithPermissionContext(ctx context.Context, claims *response.JWTClaims) context.Context {
	return context.WithValue(ctx, permissionContextKey{}, claims)
}

func PermissionContextFrom(ctx context.Context) *response.JWTClaims {
	claims, _ := ctx.Value(permissionContextKey{}).(*response.JWTClaims)
	return claims
}

type PermissionCache interface {
	Reload(ctx context.Context) error
	Can(ctx context.Context, userID string, permission string, attrs map[string]any) bool
	CanRoles(roleIDs []string, roles []constants.RoleType, permission string, attrs map[string]any) bool
	IsAdmin(roleIDs []string, roles []constants.RoleType) bool
	GetGuestPermissions() []string
	DescribeRoles(roleIDs []string) []*models.RoleSimple
}

type cachedRolePermission struct {
	PermissionKey string
	Effect        string
	Conditions    map[string]any
	HasConditions bool
	ValidLibCond  bool
	LibraryIDs    []string
}

type cachedRole struct {
	ID               string
	Name             string
	IsAdmin          bool
	IsBanned         bool
	Position         int64
	Permissions      []cachedRolePermission
	PermissionsByKey map[string][]cachedRolePermission
}

type permissionCache struct {
	roleRepo repositories.RoleRepository
	mu       sync.RWMutex
	roles    map[string]*cachedRole
	nameToID map[string]string
}

func NewPermissionCache(roleRepo repositories.RoleRepository) PermissionCache {
	return &permissionCache{
		roleRepo: roleRepo,
		roles:    map[string]*cachedRole{},
		nameToID: map[string]string{},
	}
}

func (p *permissionCache) Reload(ctx context.Context) error {
	roles, err := p.roleRepo.All(ctx)
	if err != nil {
		return err
	}
	rolePermissions, err := p.roleRepo.ListRolePermissions(ctx)
	if err != nil {
		return err
	}

	nextRoles := make(map[string]*cachedRole, len(roles))
	nextNames := make(map[string]string, len(roles))
	for _, role := range roles {
		if role == nil || role.IsDeleted {
			continue
		}
		nextRoles[role.ID] = &cachedRole{
			ID:               role.ID,
			Name:             role.Name,
			IsAdmin:          role.IsAdmin || strings.EqualFold(role.Name, string(constants.RoleTypeAdmin)),
			IsBanned:         strings.EqualFold(role.Name, string(constants.RoleTypeBanned)),
			Position:         role.Position,
			PermissionsByKey: make(map[string][]cachedRolePermission),
		}
		nextNames[role.Name] = role.ID
	}

	for _, permission := range rolePermissions {
		if permission == nil {
			continue
		}
		role, ok := nextRoles[permission.RoleID]
		if !ok {
			continue
		}
		perm := cachedRolePermission{
			PermissionKey: permission.PermissionKey,
			Effect:        permission.Effect,
			Conditions:    permission.Conditions,
			HasConditions: len(permission.Conditions) > 0,
		}
		if len(permission.Conditions) == 1 {
			if libIDs, valid := strictLibraryIDs(permission.Conditions["library_ids"]); valid {
				perm.ValidLibCond = true
				perm.LibraryIDs = libIDs
			}
		}
		role.Permissions = append(role.Permissions, perm)
		role.PermissionsByKey[permission.PermissionKey] = append(role.PermissionsByKey[permission.PermissionKey], perm)
	}

	p.mu.Lock()
	p.roles = nextRoles
	p.nameToID = nextNames
	p.mu.Unlock()
	return nil
}

func (p *permissionCache) Can(ctx context.Context, userID string, permission string, attrs map[string]any) bool {
	claims := PermissionContextFrom(ctx)
	if claims == nil {
		return false
	}
	return p.CanRoles(claims.RoleIDs, claims.Roles, permission, attrs)
}

func (p *permissionCache) CanRoles(roleIDs []string, roles []constants.RoleType, permission string, attrs map[string]any) bool {
	if permission == "" {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()

	var stackBuf [8]string
	resolvedRoleIDs := p.resolveRoleIDsInto(stackBuf[:0], roleIDs, roles)

	if p.hasBanned(resolvedRoleIDs) {
		return false
	}

	if p.hasAdmin(resolvedRoleIDs) {
		return true
	}

	if len(resolvedRoleIDs) > 1 {
		sort.Slice(resolvedRoleIDs, func(i, j int) bool {
			rI := p.roles[resolvedRoleIDs[i]]
			rJ := p.roles[resolvedRoleIDs[j]]
			posI, posJ := int64(0), int64(0)
			if rI != nil {
				posI = rI.Position
			}
			if rJ != nil {
				posJ = rJ.Position
			}
			return posI > posJ
		})
	}

	allowed := false
	for _, roleID := range resolvedRoleIDs {
		role, ok := p.roles[roleID]
		if !ok || role == nil {
			continue
		}
		for _, rolePermission := range role.PermissionsByKey[permission] {
			if rolePermission.HasConditions {
				if !rolePermission.ValidLibCond {
					continue
				}
				libraryID, ok := attrs["library_id"].(string)
				if !ok || libraryID == "" || !slices.Contains(rolePermission.LibraryIDs, libraryID) {
					continue
				}
			}
			if rolePermission.Effect == "deny" {
				return false
			}
			if rolePermission.Effect == "allow" {
				allowed = true
			}
		}
	}
	return allowed
}

func (p *permissionCache) IsAdmin(roleIDs []string, roles []constants.RoleType) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var stackBuf [8]string
	resolved := p.resolveRoleIDsInto(stackBuf[:0], roleIDs, roles)
	if p.hasBanned(resolved) {
		return false
	}
	return p.hasAdmin(resolved)
}

// DescribeRoles fills in what a role grants, for the payload the frontend evaluates locally.
func (p *permissionCache) DescribeRoles(roleIDs []string) []*models.RoleSimple {
	p.mu.RLock()
	defer p.mu.RUnlock()

	out := make([]*models.RoleSimple, 0, len(roleIDs))
	for _, id := range roleIDs {
		role, ok := p.roles[id]
		if !ok || role == nil {
			continue
		}
		permissions := make([]*models.RolePermissionEntity, 0, len(role.Permissions))
		for _, perm := range role.Permissions {
			permissions = append(permissions, &models.RolePermissionEntity{
				RoleID:        role.ID,
				PermissionKey: perm.PermissionKey,
				Effect:        perm.Effect,
				Conditions:    perm.Conditions,
			})
		}
		out = append(out, &models.RoleSimple{
			ID:          role.ID,
			Name:        role.Name,
			IsAdmin:     role.IsAdmin,
			IsBanned:    role.Name == constants.RoleTypeBanned.String(),
			Position:    role.Position,
			Permissions: permissions,
		})
	}
	return out
}

func (p *permissionCache) GetGuestPermissions() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()

	guestRoleID, ok := p.nameToID[constants.RoleTypeGuest.String()]
	if !ok {
		return nil
	}
	guestRole, ok := p.roles[guestRoleID]
	if !ok || guestRole == nil {
		return nil
	}
	keys := make([]string, 0, len(guestRole.Permissions))
	for _, perm := range guestRole.Permissions {
		if perm.Effect == "allow" && len(perm.Conditions) == 0 {
			keys = append(keys, perm.PermissionKey)
		}
	}
	return keys
}

func (p *permissionCache) hasBanned(roleIDs []string) bool {
	for _, id := range roleIDs {
		if role, ok := p.roles[id]; ok && role != nil && role.IsBanned {
			return true
		}
	}
	return false
}

func (p *permissionCache) hasAdmin(roleIDs []string) bool {
	for _, id := range roleIDs {
		if role, ok := p.roles[id]; ok && role != nil && role.IsAdmin {
			return true
		}
	}
	return false
}

func (p *permissionCache) resolveRoleIDsInto(out []string, roleIDs []string, roles []constants.RoleType) []string {
	for _, id := range roleIDs {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, role := range roles {
		if id, ok := p.nameToID[role.String()]; ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func conditionsMatch(conditions map[string]any, attrs map[string]any) bool {
	if len(conditions) == 0 {
		return true
	}
	if len(conditions) != 1 {
		return false
	}
	libraryIDs, ok := strictLibraryIDs(conditions["library_ids"])
	if !ok {
		return false
	}
	libraryID, ok := attrs["library_id"].(string)
	return ok && libraryID != "" && slices.Contains(libraryIDs, libraryID)
}

func strictLibraryIDs(value any) ([]string, bool) {
	var libraryIDs []string
	switch typed := value.(type) {
	case []string:
		libraryIDs = typed
	case []any:
		libraryIDs = make([]string, len(typed))
		for i, item := range typed {
			id, ok := item.(string)
			if !ok {
				return nil, false
			}
			libraryIDs[i] = id
		}
	default:
		return nil, false
	}
	if len(libraryIDs) == 0 {
		return nil, false
	}
	for _, id := range libraryIDs {
		if strings.TrimSpace(id) == "" {
			return nil, false
		}
	}
	return libraryIDs, true
}

func validPermissionConditions(conditions map[string]any) bool {
	return len(conditions) == 0 || conditionsMatch(conditions, map[string]any{"library_id": firstLibraryID(conditions)})
}

func firstLibraryID(conditions map[string]any) string {
	ids, ok := strictLibraryIDs(conditions["library_ids"])
	if !ok {
		return ""
	}
	return ids[0]
}
