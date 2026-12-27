# NestIQ mobile app

The project rules, stack and design tokens are in `../docs/CLAUDE.md`. Read that file first.

- `npm run typecheck`, `npm run lint` and `npm test` must pass.
- API types come from `../backend/contracts/openapi.yaml`: run `npm run api:types` after changing it.
- New code goes in `src/{features,ui,lib}`. Routes in `app/` only re-export screens.
