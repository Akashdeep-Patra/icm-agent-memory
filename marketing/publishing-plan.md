# Publishing plan (agent-run)

Goal: put ICM Agent Memory in front of coding-agent users with the promo video, the GIF clips, and honest replies in threads where people ask for a memory or MCP tool. Keep your hands off unless a site needs a login.

## 1. What I can do alone (no login needed)

| Task | How | Output |
|------|-----|--------|
| Find fresh threads | Public Reddit search and web search, read-only | New rows in `marketing/reddit-targets.md` |
| Check a thread is still open | Open the public page in the browser tool | Remove dead, locked, or removed threads |
| Read subreddit rules | Public about page of each subreddit | Rule note per thread |
| Write a custom reply | Read the thread, answer its exact question, then mention ICM | Draft saved in the targets file |
| Pick the right clip | Match the question to a GIF or the video | Asset column in the targets file |
| Update README, listings, media kit | Edit files, run `make docs-check`, commit | Commit |
| Write launch posts | Show HN text, Product Hunt text, blog draft, X and LinkedIn thread | Files in `marketing/launch-posts/` |
| Check links and assets | Curl or browser check on every URL in the copy | Link check |
| Log what was posted | Update the tracking table | `marketing/outreach-log.md` |

## 2. What needs one login from you

Reddit, Hacker News, Product Hunt, X, LinkedIn, Dev.to, and Hashnode all reject posts from a browser with no session. I cannot create accounts, and I will not create fake accounts.

Two ways to unlock full publishing:

1. **One-time sign-in on this Mac.** Log in to the site in a browser window and leave it open. I then sign in to a session I can drive through the computer tool. I read the page, fill the post, and submit only drafts that follow the rules below.
2. **You paste, I prepare.** I write the exact text and asset for each thread. You paste it in 30 seconds per post. Use this for subreddits that ban AI-written text.

Say which one you want. Until then I stop at "draft ready".

## 3. Posting rules I will follow

- Always disclose: "I built ICM" or "author here". Never post as a happy user.
- Answer the thread's real question first in 2 to 3 sentences. Name the repo last.
- Never paste the same reply twice. Each reply quotes or mirrors the thread's own problem.
- One comment per thread. Two or three comments per day at most. Different subreddits get a rest day between posts.
- Skip a thread if: it is locked, older than 30 days, the rules ban self-promo, the topic is not coding agents, or I already commented there.
- Showcase and self-promo threads are the default. On-topic answers are the exception.
- Sub notes:
  - **r/mcp**: self-promo is fine with disclosure. Use the showcase flair for new posts.
  - **r/ClaudeAI**: own project is fine with a clear description and no hype. Feed posts need OP karma over 100. Lower karma goes in the weekly Showcase Hub.
  - **r/cursor**: keep self-promo under 10 percent of activity. Text posts need context.
  - **r/LocalLLaMA**: disclosure is required. AI-written text is banned. Use the bi-weekly Project Showcase thread with plain first-person text that you edit.
  - **r/golang**: AI-written text is banned. Use the weekly Small Projects thread and keep it about the Go binary.
  - **r/selfhosted**: new projects go only in the Friday New Project Megathread.
  - **r/codex**: Showcase flair is allowed and is not blocked by the karma rule.
  - **r/coolgithubprojects** and **r/SideProject**: project sharing is the point of the sub. Disclose that it is my project.

## 4. Assets per situation

| The thread asks | Use | Why |
|-----------------|-----|-----|
| "How do you keep memory between sessions?", "plain files vs database" | `demo.gif` | Shows `icm remember` and `icm recall` in 9 seconds |
| "Best MCP memory server", "share memory across agents", "how do I connect Cursor and Claude Code" | `mcp.gif` | Shows the MCP tab and agents moving to Verified |
| "How does the whole thing work?", "show your project" | `poster.jpg` linked to `icm-promo.mp4` | 96-second overview |
| "Does it work with my editor?" | `poster.jpg` plus repo README link | README has the extension screenshots |
| Blog post | HTML video embed from `marketing/README.md` | Poster, captions, no upload needed |

Do not attach the 28 MB MP4 to a Reddit comment. Link the file or use the GIF.

## 5. Reply templates

Change the first sentence for every thread. The rest can stay close to this.

**A. "How do you keep context between sessions?" (use `demo.gif`)**

> I built ICM for this, so take this with that in mind. It keeps the memory in your repo as plain Markdown: `icm remember "..." 05-reflection` adds one line to `graphify-out/memory/LESSONS.md`, and `icm recall --query "..." --budget 150` ranks it back next session inside a token budget. No database. It also runs `icm init` to create five stage folders and rule files for Claude Code, Cursor, Codex, and Gemini CLI.
>
> GIF: `demo.gif`. Repo: <link>.

**B. "Best MCP server?" / "Share memory across agents" (use `mcp.gif`)**

> Author here. ICM has a local stdio MCP server: `icm mcp --root <workspace>`. It serves three tools: `recall_lessons`, `remember_lesson`, and `graph_query`. The memory is the same Markdown files in your repo, so all your agents read the same lessons. The VS Code extension has an MCP tab that writes the config and runs a handshake test.
>
> GIF: `mcp.gif`. Repo: <link>.

**C. "Shared memory with my team" (use `poster.jpg` + video link)**

> I built ICM because memory that lives in a database does not reach teammates. The lessons file is `graphify-out/memory/LESSONS.md`, committed with the code. Teammates and their agents read the same decisions after a pull. It also builds a local code graph of code, docs, and lessons.
>
> Video: <video link> (96 s). Repo: <link>.

**D. Showcase / self-promo thread post**

> **ICM Agent Memory: memory and a code graph in one static binary**
>
> I built a tool that keeps coding-agent memory in the repo as plain files. Five stage folders, a Markdown lessons file, a local code graph, and an optional MCP server that serves the same files. One Go binary for macOS, Linux, and Windows. No database, no API key, no network.
>
> Free and open source. Repo: <link>. 96-second demo: <video link>.

**E. Blog post outline**

> Title: "Give your coding agent memory that lives in git"
> 1. The problem: every session starts blank.
> 2. What "plain files" means: `LESSONS.md` and `graphify-out/`.
> 3. Save and recall from the CLI (embed `demo.gif`).
> 4. Connect your existing agents over MCP (embed `mcp.gif`).
> 5. The VS Code extension and the graph.
> 6. What it does not do: no database, no embeddings, local only.
> 7. Install steps and links.

## 6. Schedule

Dates are next to each step. "Me" work runs with no login.

| When | Step | Who |
|------|------|-----|
| Dec 29 | Push commit `1233302` to `main` so the raw media links work | Me, with your go |
| Dec 29 | Verify every target thread in `marketing/reddit-targets.md` is open. Drop dead ones | Me |
| Dec 29 | Post to open r/ClaudeAI Showcase Hub and r/LocalLLaMA Project Showcase | Needs login |
| Dec 30 | Run the daily scan (queries in section 7), draft 2 to 3 replies, post | Me, needs login |
| Jan 2 (Fri) | r/selfhosted New Project Megathread, and the video in a new post | Needs login |
| Jan 4 (Mon) | r/golang Small Projects thread, plain first-person text | You edit, then post |
| Jan 5 | Show HN, with the video link and a first comment | Needs login |
| Jan 6 | Dev.to blog post with the embedded video, then cross-post | Needs login |
| Jan 7 | X and LinkedIn posts with the MP4 uploaded directly | Needs login |
| Jan 8 | Product Hunt launch, `demo.gif` first, video in the description | Needs login |
| Every day | Scan, draft, post at most 2 to 3 replies, log in `marketing/outreach-log.md` | Me |

## 7. Daily scan queries

Run these on Reddit search sorted by new, last week, and on web search:

- `site:reddit.com "memory mcp" claude code`
- `site:reddit.com "claude code" "between sessions" memory`
- `site:reddit.com "cursor" "claude code" "codex" same memory`
- `site:reddit.com r/mcp "memory server"`
- `site:reddit.com "show your mcp server"`
- `site:reddit.com "graph" "mcp" "codebase"`
- `site:reddit.com r/codex memory mcp`

For each new hit, check: open, under 30 days, rule fit, and not already logged. Add good ones to the targets file.

## 8. Tracking

`marketing/outreach-log.md` gets one row per posted reply or post:

| Date | Channel | Thread or post | Asset | Status | Result (karma, comments, stars) |
|------|---------|----------------|-------|--------|---------------------------------|

Review after two weeks. Keep the channels that bring repo visits. Stop the ones that bring nothing.

## 9. What unlocks full autonomy

1. Push go-ahead for commit `1233302` (or I push it through the GitHub connection).
2. One signed-in browser session on this Mac for Reddit, Hacker News, X, LinkedIn, Dev.to, and Product Hunt, or your OK for me to drive your open logged-in windows.
3. For r/LocalLLaMA and r/golang: your edit of the plain first-person text, because those subs ban AI-written text.
