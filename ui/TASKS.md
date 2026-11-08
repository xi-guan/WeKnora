# Own frontend `ui/` (user asked 2026-11-07: "我想要一个我自己的, 只包含我想要的"; start with the frontend, code first, styling after the design)

Spec: `sweden-health/UI-BRIEF.md` (in the main tree, untracked). API: `API.md`. Built on branch `ui/start` in a separate worktree, fast-forwarded into `main` 2026-11-08 (user: "可以合"), then branch and worktree removed; `frontend/` stays as upstream's admin UI.
Stack: Vue 3 + Vite + TypeScript like `frontend/`, `marked` + `dompurify` for answers, native `fetch` for the stream, tests with `tsx --test` like `frontend/`.
Live questions share oMLX with the other session's eval runs: check `pgrep -f eval.py` first.

- [x] U1 scaffold `ui/` (Vite on 5180, `/api` proxied to `VITE_DEV_PROXY_TARGET` or `localhost:$APP_PORT`, 8080 if unset) → verify: `npm run build`, `npm run type-check`, `npm test`
  - the dev backend listens on 5175 (`APP_PORT`); 8080 is another OrbStack container. Run: `APP_PORT=5175 npm --prefix ui run dev`
- [x] U2 API client: login, refresh once on 401 (one refresh at a time), agents, sessions, history, SSE stream parser, stop → verify: tests for frames split across reads, heartbeat, refresh; live login + agent list
  - live: login through the form, 6 agents → the picker shows the 2 with their own KBs ("Svensk vård", "少年歌行"); built-ins search every KB, so they are left out
- [x] U3 process model: stream events and stored `agent_steps` → the same steps (question, search with results, thinking, automatic check, materials by document, answer, footer warning) → verify: tests on events recorded from a real run and on a `/load` message
  - fixtures: q004 of `sweden-health/runs/20261107-141240` (stream) and the same answer from `/messages/:sid/load`; same searches, passages and answer. Stored steps keep no thinking durations
  - a held draft streams as `thinking` under an event id that already closed: it becomes its own thinking step
- [x] U4 page 1 Q&A: sessions left, chat centre, process panel right; one agent picker (hidden with one agent); answer markdown, 「」 quotes, source tags, warning bar, time / steps / tokens, thumbs, stop → verify: one live Swedish question in Chromium with a screenshot; reopening the session shows the same process
  - history: kolkicin session, 55 s, 4 searches, 37 passages; quote click opens chunk 4 with the quote marked across PDF line breaks
  - live 2026-11-07 15:40 (after the other session's run), "Hur länge ska PcV ges vid erysipelas?" with Svensk vård: 23 s, forced search 5 hits, draft, 3 quote checks, 18 passages from 14 documents, warning "6 段没有附原文引用"; after a reload the same steps, without the draft's 1.4 s
  - the draft a check looks at has no flag: the stream sends it as thinking, storage as the round's `thought`; `isDraft` labels the step right before a check "回答草稿 (核对前)" in both
  - an expired token (backend restarted during the eval) sent the browser back to the login page, as intended
  - sources come from `<kb/>` tags and from quotes found in a passage handed to the model (most answers have no tags)
  - example questions come from `/agents/:id/suggested-questions`; neither agent has any yet, so the empty chat shows only the name
- [x] U5 page 2 knowledge: KB switch, document search, document text + numbered chunks → verify: screenshot, document count matches the KB
  - 952 / 97 documents; not done from the brief: the category tree (the source URL is only inside the text, `source` is empty for uploaded files), the original text above the chunks
- [x] U6 page 3 feedback: down-voted answers, detail with the process panel → verify: screenshot with one entry
  - 3 entries (the novel regression questions), detail shows answer + process
- [ ] U7 states from the brief: empty chat with 4 example questions, streaming, 0 results, "not in the KB", error with retry → verify: screenshots
- [ ] U8 backend gap: a hit found by both vector and keyword shows as one type; the brief wants "混合" → the user's call (needs a backend field)
