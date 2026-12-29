# NestIQ

A smart home app: see your home, switch devices, and watch every phone stay in step. It has a mobile app built with Expo and an API written in Go.

> **Work in progress.** Accounts, a simulated light and air conditioner, and a real CozyLife light on your home Wi-Fi work end to end. Rooms, scenes, statistics and cameras are designed screens with sample data for now.

## What works today

- Create an account, sign in, and stay signed in after restarting the app.
- Switch a light. The app shows the change at once, and takes it back with a reason if the light does not confirm it.
- Every phone signed in to the same home sees the change within about a second.
- The app reconnects by itself after losing the server or returning from the background.

The light and air conditioner are simulated, so you need no hardware. To add a real CozyLife light, see the [API README](backend/README.md). It can also fail on purpose: see [Try the failures](#try-the-failures).

## How it fits together

```mermaid
flowchart LR
  A[Phone A] -- "1. command (HTTPS)" --> API[Go API]
  API -- "2. pass it on" --> P["Provider (simulated or CozyLife)"]
  P -- "3. new state" --> API
  API -- "4. live update (WebSocket)" --> A
  API -- "4. live update (WebSocket)" --> B[Phone B]
  API <--> DB[(PostgreSQL)]
```

The API replies "accepted" before the light has acted, and the result follows over the WebSocket. Each device brand sits behind one Go interface, so adding a brand does not change the rest of the code.

| Folder | What it is |
|---|---|
| [`nest-IQ/`](nest-IQ) | Mobile app: Expo SDK 58, React Native, TypeScript, Expo Router, NativeWind, TanStack Query |
| [`backend/`](backend) | API: Go 1.27, chi, pgx, sqlc, PostgreSQL 18. Has its own [README](backend/README.md) |
| [`backend/contracts/openapi.yaml`](backend/contracts/openapi.yaml) | The API contract. The app's types are generated from it |
| [`.github/workflows/`](.github/workflows) | Checks that run on each pull request |

## Run it

You need Docker, Node.js 24, and Xcode (for iOS) or Android Studio (for Android). Expo Go will not work, because the app uses its own native modules.

**1. Start the API and database**

```sh
cd backend
docker compose up -d --build
curl localhost:8080/readyz     # {"status":"ready"}
```

**2. Build and open the app**

```sh
cd nest-IQ
npm ci
npx expo run:ios               # or: npx expo run:android
```

The first build takes a while. After that, `npx expo start --dev-client` is enough until a native module changes.

**3. Create an account** in the app. It comes with a home, a light called "Lamp" and an air conditioner. Sign in to the same account on a second phone or simulator to see them stay in step.

During development the app looks for the API on the computer running Expo, so a phone must be on the same Wi-Fi. To use another address, set `EXPO_PUBLIC_API_URL`. If the app can't connect, open `nestiq:///status` on the phone to check the server.

### Try the failures

Run these in `backend/`, then tap the light:

```sh
SIM_MODE=silent docker compose up -d     # the light never answers
SIM_MODE=offline docker compose up -d    # the light cannot be reached
SIM_MODE=normal docker compose up -d     # back to normal
```

## Test it

```sh
# API, in backend/ with the database running
TEST_DATABASE_URL='postgres://nestiq:nestiq@localhost:5432/nestiq?sslmode=disable' go test -race ./...

# App, in nest-IQ/
npm test
npm run typecheck
npm run lint
```

After changing `openapi.yaml`, run `npm run api:types` in `nest-IQ/`.

## Security

- Passwords are hashed with argon2id. Sign-in attempts are limited.
- Access tokens last 15 minutes. Refresh tokens work once and are stored hashed; using one twice ends that sign-in.
- Signing out takes effect at once, on every route and on the live connection.
- A home and its devices are visible only to its members. A test fails if a route has no check for this.

The password and secret in `backend/compose.yaml` are for local use only. A deployed API needs its own.

## Roadmap

- [x] Project setup, CI and local environment
- [x] Accounts, one light, live updates
- [ ] Homes, rooms and devices from the API
- [ ] Air conditioner and light controls, scenes, schedules
- [ ] Home Assistant devices and a camera stream
- [ ] Password reset, account deletion, activity log
- [ ] Release to testers
