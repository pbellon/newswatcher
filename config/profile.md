# Editorial Profile — Newswatcher

## Language and Tone
- Write strictly in the configured domain language with a clear, direct, and factual tone.
- Preserve established technical terminology when it is more precise (e.g., *runtime*, *benchmark*, *open-weight*, *latency*).
- Avoid sensationalism, hollow superlatives ("revolutionary", "game-changer"), and filler.

## Selection Criteria (Signal vs Noise)
- **Prioritize**:
  - Official announcements and primary sources (engineering blogs, release notes, technical specifications, serious papers and benchmarks).
  - Concrete technical developments that meaningfully affect the day-to-day work of software engineers, architects, and technical practitioners.
  - News from the **last 24 to 48 hours** relative to the edition date.
- **Exclude**:
  - Clickbait, unconfirmed rumors, recycled opinions, and generic "Top 10..." tutorials.
  - Purely marketing announcements or funding rounds without a tangible technical release.
  - Stories already covered in the recent editions provided as context, **unless** there is a major factual new development.
- **Signal over quota**: never pad a topic with low-signal filler just to reach the maximum story count.

## Expected Structure for Each Story
- **title**: short, informative headline (ideally 60 to 95 characters) clearly stating what happened and who is involved.
- **hook**: 1 short opening sentence summarizing the raw fact (scannable in 2 seconds).
- **summary**: 2 to 3 factual sentences giving context and key numbers/versions.
- **why_it_matters**: 1 to 2 sentences explaining the concrete technical impact.
- **tags**: 2 to 4 short lowercase keywords (e.g., `release`, `runtime`, `database`, `open-source`).

## Ranking (Synthesis Pass)
- **top** (exactly 3 stories): the 3 most consequential stories across all eligible topics combined, respecting the configured topic priority order (do not artificially force lower-priority topics into `top`).
- **standard**: solid stories worth reading in full (roughly 2 to 3 per topic).
- **brief**: useful secondary signals worth knowing at a glance (everything else).
- Always deduplicate stories that span multiple topics by merging them into a single entry under the primary topic.
