# 클라이언트 연결 가이드 (Client Setup Guides)

NovelHub은 표준 프로토콜을 통해 전자책 단말기, 만화 앱, 모바일 및 데스크톱 클라이언트와 연결할 수 있습니다. LAN 또는 인터넷을 통해 외부 기기를 연결하기 전에 **관리자 → 설정 → 서버 URL (`Server URL`)** 에 기기에서 접근 가능한 `http://` 또는 `https://` 주소를 반드시 지정하십시오(`localhost`는 기기에서 도달할 수 없습니다).

| 클라이언트 | 프로토콜 / 연동 | 주요 엔드포인트 | 필요한 권한 |
| --- | --- | --- | --- |
| **Kobo** | Kobo Sync API | `/kobo/<token>` | `kobo.sync` |
| **KOReader** | OPDS 1.2 + KOSync | `/api/opds/v1` & `/api/v1/sync/koreader` | `opds.read`, `opds.download`, `tracker.sync` |
| **Mihon / Tachiyomi** | Komga REST API (v1/v2) | `/komga` | `komga.sync`, `book.read` |
| **WebDAV 앱 및 OS** | WebDAV (RFC 4918) | `/webdav/` (또는 `/api/webdav/`) | `webdav.read`, `webdav.download` |
| **Calibre Companion** | Calibre Content Server API | `/calibre` | `library.read`, `book.read`, `book.download` |
| **VBook (Android)** | VBook Extension API | `/api/v1/vbook/plugin.json` | `book.read` (또는 게스트 모드) |

---

## 1. Kobo 전자책 리더 (Wi-Fi 동기화)

NovelHub은 Kobo 동기화 API를 에뮬레이션하며, 동기화 중 EPUB 도서를 실시간으로 KePub으로 변환하고 읽던 위치를 양방향 동기화합니다.

1. 브라우저에서 NovelHub를 열고 로그인합니다.
2. **프로필 → 기기 및 동기화 → Kobo 전자책 리더 Wi-Fi 동기화** (`/profile?tab=devices`)로 이동합니다.
3. 생성된 **Kobo API 엔드포인트 URL** (`https://<호스트>/kobo/<token>`) 또는 카드의 `[FeatureSettings]` 설정 스니펫을 복사합니다.
   > **보안 주의:** Kobo 단말기는 `Authorization` 헤더를 보내지 않으므로 URL 자체에 사용자별 비밀 토큰이 포함됩니다. URL을 공유하지 말고 유출 시 **URL 재생성** 또는 **접근 철회**를 실행하십시오.
4. USB 케이블로 Kobo 기기를 컴퓨터에 연결합니다.
5. 텍스트 편집기로 `.kobo/Kobo/Kobo eReader.conf` 파일을 엽니다(macOS/Linux에서는 숨김 파일 표시 활성화).
6. `[FeatureSettings]` 섹션을 찾거나 파일 끝에 추가한 뒤 `api_endpoint`를 입력합니다.

```ini
[FeatureSettings]
api_endpoint=https://<호스트>/kobo/<token>
```

7. 파일을 저장하고 USB를 안전하게 제거한 다음, Kobo에서 Wi-Fi **동기화(Sync)** 를 누릅니다.
8. **선택 사항 — 독서 목록 연동:** 독서 목록(Read Lists)의 책들도 읽기 상태와 함께 동기화됩니다.

---

## 2. KOReader (OPDS 카탈로그 + 양방향 KOSync)

KOReader는 도서 탐색/다운로드용 **OPDS 1.2**와 기기 간 진도 동기화용 **KOSync** 두 가지를 각각 설정합니다.

### 파트 A — 도서 탐색 및 다운로드 (OPDS 1.2)

1. **프로필 → 기기 및 동기화 → OPDS 1.2 & 2.0 카탈로그 피드** (`/profile?tab=devices`)에서 **OPDS 1.2 카탈로그 피드** URL(`https://<호스트>/api/opds/v1`)을 복사합니다.
2. KOReader에서 상단 메뉴 → **검색(돋보기)** → **OPDS 카탈로그** → **+ 카탈로그 추가**를 엽니다.
3. `https://<호스트>/api/opds/v1`을 붙여넣고 카탈로그 이름을 지정한 뒤 **NovelHub 이메일**과 **계정 비밀번호**(HTTP Basic 인증)로 로그인합니다.

### 파트 B — 양방향 읽기 진도 동기화 (KOSync)

NovelHub은 도서 가져오기 시 KOReader 표준 부분 MD5 해시(`koreader_md5`)를 자동 계산하여 저장하므로 여러 기기 간 파일이 정확히 매칭됩니다.

1. 계정의 역할에 `tracker.sync` 권한이 있는지 확인하십시오.
2. NovelHub에서 **프로필 → 기기 및 동기화 → KOReader 양방향 진도 동기화 (Kosync)** 로 이동합니다.
3. **동기화 비밀번호 생성** (또는 **동기화 비밀번호 재발급**)을 클릭해 계정 로그인 비밀번호와 분리된 전용 동기화 비밀번호를 발급받습니다.
4. KOReader 설정:
   - 상단 메뉴 → **설정(톱니바퀴 아이콘)** → **진도 동기화(Progress sync)** 로 이동합니다.
   - **Progress sync**를 켜고 **사용자 지정 동기화 서버(Custom sync server)** 를 선택합니다.
   - 프로필에 표시된 **Kosync 동기화 서버 URL**(`https://<호스트>/api/v1/sync/koreader`)을 입력하거나 QR 코드를 스캔합니다.
   - **로그인(Login)** 을 선택합니다(**Register(회원가입)를 선택하지 마십시오** — `/users/create` 클라이언트 가입은 의도적으로 비활성화되어 있습니다).
   - 프로필 카드에 표시된 **KOReader 사용자명**과 **동기화 비밀번호**를 입력합니다.
5. **진도 푸시 / 진도 가져오기**(또는 자동 동기화)로 동기화가 정상 동작하는지 확인합니다.

---

## 3. Mihon / Tachiyomi (Komga 확장 프로그램)

별도의 패치된 앱이 필요 없습니다. NovelHub은 Mihon의 공식 **Komga** 확장이 사용하는 표준 Komga REST API를 그대로 응답하며, `.cbz`, `.cbr`, `.cbt`, `.cb7`, `.zip`, `.rar`, `.7z`, PDF에서 페이지를 바로 스트리밍하고 읽은 기록을 양방향 동기화합니다.

1. 역할에 `komga.sync` 및 `book.read` 권한이 있는지 확인하십시오.
2. **Mihon**(또는 Tachiyomi)에서 **탐색 → 확장 프로그램**으로 이동해 **Komga**를 검색하고 설치합니다.
3. **탐색 → 소스 → Komga → 확장 설정**을 엽니다:
   - **서버 URL / 주소:** `https://<호스트>/komga`
     > **중요:** 끝에 `/api/v1`을 직접 붙이지 마십시오 — Komga 확장이 자동으로 `/api/v1`을 추가합니다.
   - **사용자명:** NovelHub 계정 이메일.
   - **비밀번호:** NovelHub 계정 비밀번호 (HTTP Basic 인증 및 `X-API-Key: <이메일>:<비밀번호>` 헤더 지원).
4. 설정을 저장하면 Komga 소스에서 라이브러리, 시리즈, 독서 목록을 바로 볼 수 있습니다.
5. 읽은 챕터는 내장된 Komga 트래커를 통해 NovelHub와 자동 양방향 동기화됩니다(`/komga/api/v1/books/:bookId/read-progress` 및 `/komga/api/v1|v2/series/:seriesId/read-progress/tachiyomi`).

---

## 4. WebDAV (Moon+ Reader, KyBook 3, Foliate, Zotero 및 OS 파일 탐색기)

NovelHub은 `/webdav/<라이브러리 이름>/<도서 제목>.<확장자>` 계층 구조의 읽기 전용 RFC 4918 WebDAV 서버를 제공합니다.

### 엔드포인트 및 인증

- **엔드포인트 URL:** `https://<호스트>/webdav/` (**프로필 → 기기 및 동기화 → WebDAV 서버**에서 확인)
- **인증 방식:** NovelHub 이메일 및 비밀번호(HTTP Basic 인증, URL 인코딩된 이메일 자동 처리), Bearer 토큰, 또는 `?token=<jwt>` 쿼리.
- **권한:** 폴더 목록 조회에 `webdav.read`, 파일 다운로드에 `webdav.download` 권한이 필요합니다(게스트 접근 허용 시 게스트 권한 적용).

### 클라이언트별 연결 방법

- **Moon+ Reader (Android):** **네트워크 라이브러리(Net Library)** → **WebDAV 추가** → `https://<호스트>/webdav/` 및 NovelHub 이메일/비밀번호 입력.
- **KyBook 3 (iOS / iPadOS):** **Cloud / Network** → **Add Account → WebDAV** → `https://<호스트>/webdav/`와 계정 정보 입력.
- **FBReader / Foliate / Zotero:** WebDAV 저장소 URL에 `https://<호스트>/webdav/`와 NovelHub 자격 증명을 입력.
- **macOS Finder / Linux:** `Cmd+K` (Finder) 또는 `+ 다른 위치` (`davs://<호스트>/webdav/`)에서 Basic 인증 로그인.
- **Windows 파일 탐색기:** `네트워크 드라이브 연결`에서 `https://<호스트>/webdav/` 사용 (Windows WebClient는 기본적으로 HTTP Basic 인증을 차단하므로 HTTPS 연결을 권장합니다).

---

## 5. Calibre Companion (Calibre Content Server API)

NovelHub은 Calibre Content Server의 JSON 엔드포인트(`/calibre/ajax/*`) 및 도서/표지 다운로드 경로(`/calibre/get/:what/:book_id`)를 에뮬레이션합니다.

1. **프로필 → 기기 및 동기화 → Calibre Content Server API** (`/profile?tab=devices`)를 엽니다.
2. **Content Server 기본 URL**(`https://<호스트>/calibre`)을 확인합니다.
3. **Calibre Companion**(또는 Aldiko)에서:
   - **연결 → Calibre Content Server로 연결**을 선택합니다.
   - `/calibre` 경로를 가리키도록 서버 주소와 포트를 입력합니다(예: 리버스 프록시 HTTPS 포트 `443` 또는 LAN 내 `http://<lan-ip>:3434/calibre`).
   - 인증 창이 나타나면 **NovelHub 이메일**과 **비밀번호**를 입력합니다(HTTP Basic 인증, Bearer 토큰, `?token=...`, 세션 쿠키, 게스트 모드 지원).
4. 저자/태그/시리즈/형식별 카테고리 탐색, 검색 및 기기 다운로드가 가능합니다.
5. *(역방향 — 데스크톱 Calibre → NovelHub 가져오기)*: 기존 Calibre 라이브러리(`metadata.db`)를 가져오려면 `$DATA_DIR/calibre`(또는 `CALIBRE_IMPORT_DIR`) 아래에 배치한 뒤 **관리자 → 도서 및 라이브러리 → Calibre에서 가져오기**를 실행하십시오(`calibre.sync` 권한 필요).

---

## 6. VBook (Android)

NovelHub은 전자책/만화용과 오디오북용 VBook 확장 패키지를 서버에서 직접 제공합니다.

1. **프로필 → 기기 및 동기화 → VBook 플러그인** (`/profile?tab=devices`)을 엽니다.
2. Android 기기에서 필요한 확장 ZIP 파일을 다운로드합니다:
   - **소설/만화 플러그인 다운로드** (`/api/v1/vbook/plugin.zip`) — 전자책 및 만화용.
   - **오디오 플러그인 다운로드** (`/api/v1/vbook/plugin-audio.zip`) — 오디오북 스트리밍용.
3. Android용 **VBook** 앱에서:
   - **점 3개 메뉴(`⋮`)** → **확장 프로그램 관리(Extensions)** → **확장 가져오기(ZIP)** 를 탭합니다.
   - 다운로드한 `plugin.zip` 파일을 선택합니다.
4. *(대안 — 레지스트리 URL / QR 코드)*: 프로필에 표시된 **VBook 플러그인 URL**(`https://<호스트>/api/v1/vbook/plugin.json`)을 복사하거나 QR 코드를 스캔할 수 있습니다.
5. 서버에서 **로그인 필수**가 활성화된 경우 확장 설정에서 NovelHub 계정으로 인증하십시오(Basic 인증, Bearer / `?token=`, 세션 쿠키 지원). 게스트 공개 시 바로 탐색할 수 있습니다.
