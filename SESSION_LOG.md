# Session log — 2026-05-26

Build log for the `whatsapp-edu` app. Written as a recap so you can come back to this and pick up the trail.

---

## 1. What you asked for (initial brief)

> A WhatsApp Cloud API app in Go, used by schools.
> - Full auth (login/registration)
> - A school manages multiple subjects
> - Each teacher has their own login for their allocated subjects
> - The school admin/principal can filter across all subjects
> - Dashboard + Inbox pages
> - Connected to Claude (or any model) through a key per school
> - Students are registered per subject; one student can belong to many subjects
> - Each subject has its own WhatsApp credentials (phone_number_id, access token, etc.)
> - Aim: students message a subject's WhatsApp number (e.g. "Maths"); the AI tutors them.

---

## 2. Decisions taken

| Question | Answer |
|---|---|
| DB + web stack | **Postgres + Gin + GORM** |
| Frontend | **Server-rendered `html/template` + HTMX + Tailwind (CDN)** |
| Student enrollment | **Pre-registered by teacher/admin** (only known WhatsApp numbers get bot replies) |
| AI scope | **Pluggable — Claude or OpenAI** |
| WhatsApp routing | Replaced direct Meta webhook with **callback URL** pushed to by upstream messaging service |
| Outbound (bot → student) | **Kept direct to Meta** using each subject's stored access token |
| Callback identity | Routing by `phone_number_id`, optional `messaging_client_id` cross-check |
| Callback auth | Optional `X-Callback-Secret` header. Currently disabled per your request. |

---

## 3. Architecture

```
cmd/server/main.go              # wires everything
internal/
  ai/                           # Claude + OpenAI providers (provider.go, claude.go, openai.go)
  chat/orchestrator.go          # inbound → student lookup → AI → outbound + persistence
  config/config.go              # env loading
  crypto/aesgcm.go              # AES-256-GCM for at-rest encryption
  db/db.go                      # GORM init + auto-migrate
  handlers/
    auth.go                     # login/register/logout
    dashboard.go
    inbox.go                    # incl. HTMX 5s auto-refresh
    settings.go                 # per-school AI config
    subjects.go
    students.go
    teachers.go
    callback.go                 # NEW — upstream messaging service push
    (webhook.go DELETED)        # old Meta direct webhook — removed
  middleware/auth.go            # session check + admin gate
  models/
    school.go, user.go, subject.go, student.go, conversation.go, message.go
  web/renderer.go               # template loader
  whatsapp/client.go            # Meta Cloud API send + (legacy) webhook parser

templates/
  layouts/base.html
  partials/nav.html
  auth/{login,register}.html
  dashboard/index.html
  subjects/{index,form}.html
  students/{index,form}.html
  teachers/{index,form}.html
  inbox/{index,conversation,messages_partial}.html
  settings/index.html
```

### Data model

- `schools` — name, slug, ai_provider, ai_model, ai_api_key_cipher (encrypted)
- `users` — belongs to school, role = `admin` | `teacher`
- `subjects` — belongs to school, has WhatsApp creds + system prompt + optional messaging_client_id
- `students` — belongs to school, has WhatsApp phone number (E.164)
- `subject_teachers`, `subject_students` — many-to-many joins
- `conversations` — unique per (subject, student)
- `messages` — direction = `in` | `out`, body, wa_message_id

### Role scoping

- Admin sees the whole school (all subjects, students, teachers, inbox).
- Teachers' queries are joined through `subject_teachers` so they only see their assigned subjects + the students enrolled in them + their conversations.

---

## 4. WhatsApp flow (current)

```
Student WhatsApp message
        ↓
Meta (Cloud API)
        ↓
Your upstream messaging service
        ↓
POST http://<this-app>/callback/whatsapp
{
  "client_id": "...",
  "event_time": "...",
  "payload": {
    "type": "inbound_message",
    "from": "27821234567",
    "message_id": "wamid...",
    "phone_number_id": "1098...",
    "body": "What is 2x + 3 = 11?",
    "received_at": "...",
    "context_id": ""
  }
}
        ↓
CallbackHandler:
  - find Subject by phone_number_id
  - if Subject has messaging_client_id set, cross-check envelope.client_id
  - hand off to Orchestrator
        ↓
Orchestrator (internal/chat/orchestrator.go):
  - find enrolled Student by `from` phone (rejects unknown)
  - get/create Conversation
  - load history
  - save inbound message
  - decrypt school's AI API key + subject's WA access token
  - call Claude or OpenAI with subject's system prompt + history + user message
  - send reply via Meta Cloud API directly (graph.facebook.com)
  - save outbound message + bump last_message_at
        ↓
Inbox page (HTMX) auto-refreshes every 5s and shows the conversation
```

Also handles `payload.type = "status_update"` (logged) and `"template_status_update"` (acked, ignored).

---

## 5. Running it

```bash
# First time / after reboot
docker start whatsapp-edu-postgres
cd c:/Users/mdawe/Whatsapp/whatsapp-edu
go run ./cmd/server
# → http://localhost:8083
```

The dedicated Postgres container is on **port 5433** (so it doesn't clash with your other Postgres containers `debt-postgres` on 5432 and `mxcal-postgres-1` on 5434).

Useful:

```bash
docker ps --filter name=whatsapp-edu-postgres
docker exec -it whatsapp-edu-postgres psql -U postgres -d whatsapp_edu
docker stop whatsapp-edu-postgres
netstat -ano | findstr :8083
```

---

## 6. Issues we ran into + fixes

| Issue | Cause | Fix |
|---|---|---|
| Port collision | You wanted 8083 not 8080 | Updated `APP_ADDR` and `APP_BASE_URL` in `.env` |
| `value too long for type character varying(128)` when saving subject | `WAVerifyToken` and `AIModel` were `varchar(128)`, too short for some inputs | Changed both to `type:text`; GORM AutoMigrate widened the columns on next restart |
| Wanted callback URL instead of Meta direct webhook | Upstream messaging service owns Meta, pushes to us | Deleted `webhook.go`; built `callback.go` matching your exact `{client_id, event_time, payload}` wrapper; added optional `X-Callback-Secret`; added `MessagingClientID` to `Subject` |
| Bot replying "Sorry — I couldn't get an answer right now" | Anthropic returned 400 "credit balance is too low" | Top up at https://console.anthropic.com/billing OR switch provider to OpenAI in Settings |
| ngrok started but couldn't dial out | Home router's DNS only returned IPv6 for `connect.ngrok-agent.com` | Didn't need ngrok in the end — upstream already reaches the app at `localhost:8083` via some other public route (incoming IP `20.87.120.146` is Microsoft Azure) |

---

## 7. Current state (end of session)

- App code: **clean compile, `go vet` clean**.
- DB: Postgres in Docker (`whatsapp-edu-postgres` on port 5433). Schema is auto-migrated on startup.
- Callback: open, no `X-Callback-Secret` required (per your request).
- Upstream is successfully reaching `POST /callback/whatsapp` from Azure (`20.87.120.146`).
- Subject + student lookup works.
- Outbound to Meta works (delivery callbacks come back as `status_update` → `delivered`).
- AI call to Claude fails with **credit-balance-too-low** — needs Anthropic top-up OR switch to OpenAI in Settings.

---

## 8. Things deliberately left out (v2 candidates)

- Meta `X-Hub-Signature-256` HMAC verification (was for the direct webhook — N/A now)
- Background worker queue (currently a goroutine per callback — fine for pilot)
- Image/audio/document/button/list/flow WhatsApp message types — text-only for v1
- Persisting `status_update` against `messages.status` (currently logged only)
- Forgot password, email verification, audit logs, per-student rate limits
- Tests
- Sending outbound through the upstream messaging service (currently direct to Meta; needs your send API spec if you want this)

---

## 9. Files in `.env` (current values)

```
DATABASE_URL=postgres://postgres:postgres@localhost:5433/whatsapp_edu?sslmode=disable
APP_ADDR=:8083
APP_BASE_URL=http://localhost:8083
SESSION_SECRET=<32 random bytes, generated>
APP_ENCRYPTION_KEY=<32 random bytes base64, generated — DO NOT lose this; it decrypts all stored tokens/keys>
DEFAULT_CLAUDE_MODEL=claude-sonnet-4-6
DEFAULT_OPENAI_MODEL=gpt-4o-mini
CALLBACK_SHARED_SECRET=     # empty = no auth gate on callback
GIN_MODE=debug
```

**Important:** `APP_ENCRYPTION_KEY` is the master key. If you lose it, every stored WhatsApp access token and AI API key in the DB becomes unrecoverable. Back up `.env`.

---

## 10. To pick up next time

Most likely next steps:
1. **Resolve AI billing** — top up Anthropic or switch the school's provider to OpenAI in Settings, then send a test WhatsApp.
2. **Set `CALLBACK_SHARED_SECRET`** before exposing publicly (currently the callback is open).
3. **Persist message status** — add a `Status` column to `messages` and update from `status_update` callbacks so the inbox can show "delivered" / "read" ticks.
4. **Sort out a clean public route** — your upstream is reaching the app from Azure (`20.87.120.146`), which means there's a public proxy/port-forward we haven't documented. Worth pinning down before production.
5. **Decide on outbound** — either keep direct-to-Meta (current) or route through the upstream messaging service's send API.
