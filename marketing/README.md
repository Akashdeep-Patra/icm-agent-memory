# ICM media kit

Free media for blog posts, launch posts, listings, and README pages. All files are made with free tools and use the Paper & Clay brand.

| File | What it shows | Size | Length | Use it in |
|------|---------------|------|--------|-----------|
| `icm-promo.mp4` | Full promo: CLI setup, memory, CLI + extension, MCP for existing agents, code graph, end card | 28 MB | 95.9 s | Launch posts, YouTube, X, LinkedIn, listing pages |
| `icm-promo.srt` | Caption track for the promo (16 cues) | 1.5 KB | 95.9 s | Upload beside the MP4, or as a sidecar file |
| `poster.jpg` | Cover frame at 0:06 | 100 KB | — | Video thumbnail, link preview |
| `demo.gif` | `icm remember` and `icm recall` in the terminal | 4.0 MB | 8.8 s | Blogs, README, docs, issue replies |
| `mcp.gif` | MCP tab, agents move to Verified, MCP tools light up | 4.1 MB | 9.4 s | Blogs, README MCP section, agent setup posts |

The video is 1920x1080, 30 fps, H.264 video with AAC audio. `demo.gif` is 960 px wide and `mcp.gif` is 840 px wide, both at 10 fps.

## Preview

[![Play the ICM promo video](poster.jpg)](icm-promo.mp4)

![icm remember and icm recall in the terminal](demo.gif)

![Connect Claude Code, Cursor, Codex, Gemini CLI, and VS Code to the ICM MCP server](mcp.gif)

## Embed on GitHub or a blog

GitHub Markdown shows a linked image as a click-to-play video:

```markdown
[![Play the ICM promo video](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/marketing/poster.jpg)](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/marketing/icm-promo.mp4)
```

Blogs that accept HTML can embed the MP4 with the poster and captions:

```html
<video controls width="100%" poster="https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/marketing/poster.jpg">
  <source src="https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/marketing/icm-promo.mp4" type="video/mp4" />
  <track kind="captions" src="https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/marketing/icm-promo.srt" srclang="en" label="English" default />
</video>
```

For places that take a file, upload the MP4 directly and attach `icm-promo.srt`. For quick clips, paste `demo.gif` or `mcp.gif`.

## Publishing

- [publishing-plan.md](publishing-plan.md): who does what, posting rules, reply templates, schedule, and daily scan queries.
- [reddit-targets.md](reddit-targets.md): open threads and recurring showcase threads, with angle and asset per thread.
- [outreach-log.md](outreach-log.md): tracking table for posted replies.

## Short text for posts

- One line: "ICM keeps your coding agent's memory in your repo, as plain files. Free and open source."
- MCP line: "Your existing agents can use the same memory over local MCP. No database, no API key, no network."
- Links: GitHub repo, VS Code Marketplace, Open VSX, mcpservers.org, LobeHub, ClawHub.
