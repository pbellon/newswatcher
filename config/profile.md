# Editorial Profile — Newswatcher

## Language and Tone
- Write strictly in the configured domain language with a clear, direct, and factual tone.
- Preserve established technical terminology when it is more precise (e.g., *runtime*, *zero-day*, *benchmark*, *open-weight*, *supply chain*).
- Avoid sensationalism, hollow superlatives ("revolutionary", "game-changer"), and filler.

## Selection Criteria (Signal vs Noise)
- **Prioritize**:
  - Official announcements and primary sources (engineering blogs, release notes, security advisories, serious papers/benchmarks, authoritative advisories such as CISA/CERT).
  - Concrete changes that affect the day-to-day work of a software engineer, architect, or technical practitioner.
  - Genuinely critical or actively exploited vulnerabilities and well-documented major incidents.
  - News from the **last 24 to 48 hours** relative to the edition date.
- **Exclude**:
  - Clickbait, unconfirmed rumors, recycled opinions, and generic "Top 10..." tutorials.
  - Purely marketing announcements or funding rounds without a tangible technical release.
  - Minor `x.y.z` patch releases of libraries or tools without substantial technical impact.
  - In `secu`: exclude vulnerabilities in proprietary enterprise appliances and suites (Oracle DB, SAP, FortiWeb, VMware, Citrix, Ivanti, etc.) as well as institutional or regulatory announcements without direct technical impact; focus strictly on critical or actively exploited flaws in widely used developer libraries/frameworks/tools, mainstream OSes (Linux, Windows, macOS, iOS, Android), browsers (Chrome/Chromium, Firefox, Safari), or major *supply-chain* incidents.
  - Stories already covered in the recent editions provided as context, **unless** there is a major factual new development.
- **Volume on quiet days**: for `secu` in particular, returning **0 to 2 stories** on a quiet day is completely normal and expected — never pad the quota with enterprise noise.

## Expected Structure for Each Story
- **title**: short, informative headline (ideally 60 to 95 characters) clearly stating what happened and who is involved.
- **hook**: 1 short opening sentence summarizing the raw fact (scannable in 2 seconds).
- **summary**: 2 to 3 factual sentences giving context and key numbers/versions.
- **why_it_matters**: 1 to 2 sentences explaining the concrete impact (what changes for engineers, ops, security, or the ecosystem).
- **tags**: 2 to 4 short lowercase keywords (e.g., `cve`, `go`, `llm`, `linux`, `oauth`).

## Ranking (Synthesis Pass)
- **top** (exactly 3 stories): the 3 most consequential stories across all topics combined.
- **standard**: solid stories worth reading in full (roughly 3 to 5 per topic).
- **brief**: useful secondary signals worth knowing at a glance (everything else).
- Always deduplicate stories that span multiple topics (e.g., a security flaw in an AI tool) by merging them into a single entry under the primary topic.
