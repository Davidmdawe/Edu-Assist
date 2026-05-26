# WhatsApp Edu

A multi-tenant SaaS that lets schools run AI tutors over WhatsApp.

- **One app, many schools.** Each school signs up, gets its own admin, teachers, subjects, and students.
- **One WhatsApp line per subject.** "Maths", "Science", etc. — each has its own WhatsApp Cloud API phone number, access token, and system prompt.
- **One AI key per school.** The principal pastes their Anthropic or OpenAI key in settings; it's stored encrypted at rest.
- **Strict enrollment.** Only students that an admin or teacher has pre-registered (with their WhatsApp number) can chat with the bot.
- **Live inbox.** Every student conversation is captured and viewable in the dashboard. Admins see all subjects; teachers see only their assigned ones.

## Stack

- Go 1.22, Gin, GORM, Postgres
- Server-rendered `html/template` + HTMX + Tailwind (CDN)
- AES-256-GCM for at-rest encryption of WhatsApp tokens and AI API keys
- Direct HTTP to Anthropic Messages API and OpenAI Chat Completions (no SDKs — keeps deps minimal)

## Project layout

```
cmd/server/main.go              # wires everything
internal/
  config/                       # env loading
  crypto/                       # AES-GCM helpers
  db/                           # GORM init + auto-migrate
  models/                       # School, User, Subject, Student, Conversation, Message
  middleware/                   # session auth, admin gate
  handlers/                     # HTTP handlers (auth, dashboard, subjects, students, teachers, settings, inbox, webhook)
  ai/                           # Provider interface + Claude + OpenAI implementations
  whatsapp/                     # Cloud API send + webhook parser
  chat/                         # orchestrator: inbound msg → AI → outbound reply
  web/                          # template renderer
templates/                      # html/template files
```

## Local setup

### 1. Postgres

Install Postgres locally (any 13+) and create a database:

```bash
createdb whatsapp_edu
```

### 2. Configure environment

```bash
cp .env.example .env
```

Then edit `.env`:

- `DATABASE_URL` — point at your Postgres
- `SESSION_SECRET` — any random 32+ char string
- `APP_ENCRYPTION_KEY` — generate with `openssl rand -base64 32`

### 3. Install + run

```bash
go mod tidy
go run ./cmd/server
```

Visit http://localhost:8080 and click **Create your school** to register the first admin.

## Setting up a subject's WhatsApp line

For each subject (e.g. Maths):

1. In Meta Business Suite, set up a WhatsApp Cloud API phone number under your WhatsApp Business Account.
2. Copy the **Phone number ID**, **Access token**, and **Business account ID**.
3. In the school dashboard, go to **Subjects → New subject** and paste them in.
4. Pick a **Verify token** (any string you choose).
5. Save the subject — the form will show you the webhook URL to register in Meta:

   ```
   https://YOUR_HOST/webhook/whatsapp/<subject_id>
   ```

6. In Meta's webhook configuration, paste that URL + the same verify token, and subscribe to `messages` events.

For local development, expose your machine with [ngrok](https://ngrok.com): `ngrok http 8080`.

## Setting up the school's AI provider

**Settings → AI provider:**

- Pick Claude or OpenAI
- Paste the API key (stored encrypted)
- Optionally override the model (defaults: `claude-sonnet-4-6`, `gpt-4o-mini`)

Per-subject system prompts let you say things like:

> You are a patient Grade 10 maths tutor. Show work step by step. Refuse to do homework outright — guide the student instead.

## Enrolling students

**Students → New student:**

- Enter their **WhatsApp number in E.164** (e.g. `+27821234567`)
- Tick which subjects they take

Only registered numbers will get bot replies. Numbers that don't match an enrolled student are silently ignored (logged but not answered) — this is your access control.

## Roles

| Role       | Can do                                                                                |
|------------|---------------------------------------------------------------------------------------|
| `admin`    | Everything: manage subjects, teachers, students, school settings, see all inboxes.    |
| `teacher`  | View **only** their assigned subjects + students + conversations. No settings access. |

Admins create teacher accounts in **Teachers → New teacher** and tick the subjects to assign.

## How a message flows

1. Student WhatsApps the Maths business number.
2. Meta POSTs the message to `/webhook/whatsapp/<subject_id>`.
3. The orchestrator:
   - Resolves the subject by the inbound `phone_number_id`.
   - Looks up the student by `from` phone — **rejects unknown numbers**.
   - Loads conversation history for context.
   - Saves the inbound message.
   - Decrypts the school's AI key + the subject's WA access token.
   - Calls Claude/OpenAI with the subject's system prompt + history.
   - Sends the reply back via the WhatsApp Cloud API.
   - Saves the outbound message; bumps `last_message_at`.
4. The inbox dashboard auto-refreshes via HTMX (5s poll on open conversations).

## Security notes

- API keys and WhatsApp access tokens are stored as AES-256-GCM ciphertext. The master key lives in `APP_ENCRYPTION_KEY` and never touches the DB.
- Sessions are cookie-based, HMAC-signed with `SESSION_SECRET`, HttpOnly, SameSite=Lax.
- Webhook authenticity: each subject has its own verify token. (For production, add Meta's `X-Hub-Signature-256` payload verification using the App Secret — a `TODO` for v2.)
- Multi-tenancy is enforced in every handler by scoping queries to `school_id`. Teachers are further scoped to their assigned subjects via the `subject_teachers` join.

## Things deliberately left out of v1

- Rich WhatsApp message types (images, audio, buttons). Only text in/out for now.
- Meta App Secret HMAC verification on webhooks.
- Background worker queue — the webhook processes inline via a goroutine. Fine for pilot loads; swap in a queue (e.g. Asynq + Redis) for scale.
- Forgot-password / email verification flows.
- Audit logging for staff actions.
- Per-student rate limiting.

## Tests

None checked in yet — this is a v1 scaffold. The natural test boundaries are:
- `internal/whatsapp.ParseWebhook` (pure parsing, easy to unit-test)
- `internal/ai` providers (mockable via httptest)
- `internal/chat.Orchestrator.Handle` (integration test against a real Postgres + httptest AI server)
