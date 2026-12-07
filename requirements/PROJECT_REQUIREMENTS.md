# Vaidyantra — project requirements

> Status: initial project brief plus competitor scan (7 December 2026). This public repository is the single project for this hackathon. Do not add credentials, confidential material, private health or journal entries, or identifiable participant data.

## Project boundary

Vaidyantra is the **only project** for this hackathon workspace and submission. All planning, research, implementation, tests, Codex evidence, documentation, and release work for this challenge must be about Vaidyantra and maintained in this repository or its designated Vaidyantra workspace.

Do not continue, import, reference, or submit any previous project or its code, product requirements, research, design, assets, or evidence as part of Vaidyantra. Start this project independently from its own requirements and record only work performed for Vaidyantra. This boundary does not make claims about or alter any separate repository.

## Purpose and product direction

Start from this empty repository with a clear, reviewable product definition and an honest development history. Vaidyantra is exploring a personal wellbeing and life-planning application for people who want to coordinate daily routines and reflect on progress.

The long-term product hypothesis may span daily planning, tasks, calendar, notes, journaling, habits, mood, movement, wellbeing, meal planning, personal finance, and optional AI-supported reflection. These are not approved MVP commitments. Select one coherent workflow before implementation; do not build a shallow copy of every competitor.

## Market scan (public vendor documentation)

This is a **feature inventory from vendors' own public product/help pages**, not an independent test, exhaustive review of every app or plan, or proof that the features work equally in every country, plan, and platform. Product offerings change. Recheck linked source pages before using specific claims in public marketing. “Gap” below means a capability not yet specified for Vaidyantra, not a conclusion that no competitor offers it.

### Integrated planning, tasks, and calendars

- **Todoist:** inbox and task capture; projects/sections/subtasks; recurring dates, reminders, priorities, labels, filters, list/board/calendar views, search, offline mode, email forwarding, integrations, Google Calendar sync, AI task breakdown/next-step suggestions, natural-language task creation and MCP connections. Sources: [features/help](https://www.todoist.com/help/todoist/features), [AI tools](https://www.todoist.com/ai-tools), [task management](https://www.todoist.com/task-management).
- **Motion:** tasks, projects, meetings/events, docs, dashboards and workspaces; auto-scheduling that adapts to availability, duration, priority, deadlines and dependencies; AI chat, agenda, project templates/workflows, meeting notes/action items, email/voice capture, integrations, global search and booking links. Sources: [Motion help center](https://www.usemotion.com/help), [What is Motion?](https://www.usemotion.com/help/getting-started/what-is-motion).
- **Reclaim 2.0:** AI calendar assistant/chat, central planner and preview-before-apply mode; flexible habit and focus-time agents; buffers/breaks, smart meetings, meeting-load protection, scheduling links, task integrations, time tracking, calendar insights, issue detection and MCP connections. Sources: [Reclaim 2.0 FAQ](https://help.reclaim.ai/en/articles/15280604-reclaim-2-0-faq), [2.0 feature docs](https://help.reclaim.ai/en/collections/19647810-reclaim-2-0-help-docs). Older 1.0 feature pages are explicitly marked legacy, so do not treat them as current without checking.
- **TickTick:** tasks, recurring schedules, calendar views, Eisenhower matrix, focus/Pomodoro timer, habits with goals/statistics, countdowns, reminders, widgets and AI assistant. Sources: [official feature page](https://ticktick.com/), [help center](https://help.ticktick.com/), [beginner guide](https://help.ticktick.com/articles/7054286604315131904).

### Habits, mood, and reflection

- **Daylio:** quick mood/activity diary; notes, templates, photos and voice memos; calendar/list/search; customizable moods, tags and themes; goals and habit challenges; reminders; charts, mood/activity correlations with confidence indicators; Year in Pixels; app lock, backup and PDF/CSV export. Sources: [official product page](https://daylio.net/), [statistics details](https://daylio.net/faq/docs/daylio-faq/about/activity-and-mood-statistics/), [goals](https://daylio.net/faq/docs/daylio-faq/tutorials/setting-up-goals/).
- **Rosebud:** guided and custom journals/prompts; typed and voice journaling; AI reflections and follow-up questions; personalized personas; weekly reports and pattern summaries; goal-linked support; export/delete controls, device lock and privacy/security claims. Treat its healthcare-related claims as vendor claims, not a compliance certification for Vaidyantra. Sources: [custom journals](https://help.rosebud.app/daily-journaling/custom-journals), [voice journaling](https://help.rosebud.app/tools-for-growth/voice-journaling), [AI personalization](https://help.rosebud.app/ai-analysis/ai-personalization), [therapy/coaching product page](https://www.rosebud.app/therapy-and-coaching).
- **Fabulous:** structured morning/afternoon/evening routines, habit checklists, guided multi-week journeys and shorter challenges, motivational audio coaching, guided activities, focus tools and community support. Sources: [how it works](https://help.thefabulous.co/en/articles/101000427430), [official product page](https://www.thefabulous.co/).
- **Finch:** daily goals, self-care activities and areas, reflections, breathing exercises, guided quests/adventures, customizable reminders/widgets, social encouragement and gamified virtual-pet progression. Sources: [official overview](https://finchcare.com/about-finch), [goal setup](https://help.finchcare.com/hc/en-us/articles/37779940291213-Creating-and-Completing-Goals), [self-care areas](https://help.finchcare.com/hc/en-us/articles/37780731973133-Self-Care-Areas).
- **Headspace and Calm:** large guided meditation/mindfulness libraries; beginner programs; sleep stories/sounds/music and wind-downs; breathing, focus and movement content; daily or themed sessions; family content and multi-device access. Sources: [Headspace app](https://www.headspace.com/app), [Headspace meditation](https://www.headspace.com/meditation), [Calm overview](https://support.calm.com/hc/en-us/articles/115002474527-Calm-Who-We-Are).

### Health, food, and finance

- **WHOOP:** wearable-based continuous biometrics; sleep, strain, recovery and stress; personalized baselines and trends; activity/workout logging; behavior journal and behavior/recovery correlations; daily outlook/review; AI coaching; health reports and integrations (plan/device dependent). Sources: [membership feature matrix](https://support.whoop.com/s/article/Membership-Features-Benefits?language=en_US), [recovery impacts](https://support.whoop.com/s/article/Recovery-Insights?language=en_US), [AI guidance](https://www.whoop.com/us/en/thelocker/new-ai-guidance-from-whoop/).
- **MyFitnessPal:** food and exercise diary; large food database; barcode, image and voice logging in supported plans/platforms; calorie and macro goals by meal/day; food analysis, timestamps and progress reports; recipes; meal plans personalized to goals, cuisine, time, allergies and preferences; grocery lists and partner shopping. Sources: [plan comparison](https://support.myfitnesspal.com/hc/en-us/articles/34889191368077-The-difference-between-Free-Premium-and-Premium), [meal planner](https://support.myfitnesspal.com/hc/en-us/articles/34603055097869-How-to-use-the-Meal-Planner).
- **YNAB:** envelope/zero-based budgeting workflow, transaction/account synchronization, category allocation, spending targets, savings goals, debt/loan payoff planner, spending/net-worth reports, mobile widgets and household sharing. Sources: [features](https://www.ynab.com/features), [pricing/features](https://www.ynab.com/pricing).
- **Rocket Money:** connected-account and transaction aggregation, categorization, spending/budget views, recurring subscriptions/bills detection and alerts, cancellation assistance, savings goals, net worth and credit monitoring, account sharing, exports, bill negotiation and AI assistant (tier/region dependent). Sources: [FAQ](https://www.rocketmoney.com/faq), [Premium features](https://help.rocketmoney.com/en/articles/2677184-premium-membership-features).

## Cross-product feature map

Competitors demonstrate user-facing patterns worth evaluating, not an obligation to match feature-for-feature:

1. **Capture and organization:** inbox/quick-add, natural-language or voice capture, projects, subtasks, tags, search, recurrence and reminders.
2. **Planning:** calendar views, time blocks, priorities, flexible auto-rescheduling, availability, buffers, weekly/daily agenda and integrations.
3. **Execution:** focus timer, next-action guidance, routines, habit history, widgets and interruption/recovery paths.
4. **Reflection:** mood/activity logs, journal prompts, structured programs, progress views, correlations, reports and data export.
5. **Health and food:** wearable/activity/sleep data, nutrition database, meal planning, dietary preferences, allergies, recipes and grocery list.
6. **Money:** budgets, categorized transactions, bills/subscriptions, goal tracking, debt planning, net worth and account links.
7. **Personalization and trust:** configurable routines/areas, accessibility, backup/export/delete, permissions, privacy controls, optional integrations and clear plan limits.
8. **AI and automation:** planning and writing help, contextual insights, scheduling changes, generated tasks, agents and external agent/MCP access. Consequential changes are reviewable or reversible in stronger patterns.

## Vaidyantra gap register and build direction

No Vaidyantra product features have been selected or implemented yet; this repository remains a requirements-first project. The gaps below identify what the initial brief had not specified. Research comparison alone does not validate user demand.

### Candidate MVP gaps to test (prioritize before implementation)

- **One integrated daily loop:** a short check-in (capacity, mood/energy if desired) → a realistic plan from chosen priorities and available time → completion/partial/rest/carry-forward → brief reflection → weekly review. This is a product hypothesis to validate, not an approved scope.
- **Plan-change recovery:** when time or capacity changes, offer a small set of clear actions (keep, shorten, move, drop) with preview, reason, and undo. Preserve user choice; do not silently reshuffle.
- **Low-friction capture and retrieval:** quick task/note capture, optional voice later, recurrence, search, and a visible inbox. Validate which capture modes users actually need.
- **Gentle, non-punitive progress:** support partial completion, rest, pause, flexible frequencies, and history without streak-loss pressure or shame-based alerts.
- **Evidence-aware reflection:** show user-entered observations and time range; label correlations as uncertain and avoid causal or clinical claims. Let users inspect, correct, export, or delete source entries.
- **Privacy and data ownership:** local/self-host option is a possible differentiator, but requires explicit architecture and threat model. Define data minimization, encryption, backup/export/delete, access control, logs, retention, and AI-provider boundaries before storing sensitive entries.
- **Accessible, interruption-friendly UX:** keyboard/screen reader support, mobile layouts, time-zone handling, autosave/recovery, understandable errors, and reduced motion should be designed in rather than added after MVP.
- **Honest AI assistance:** optional, user-initiated, scoped to selected data, explain sources/uncertainty, preview any changes, request confirmation before edits, and work without AI for core tasks. Test against non-AI baseline usefulness.

### Areas to defer until validated and safely designed

- Full nutrition database, barcode/photo food recognition, calorie/macro targets, prescribed meal plans, allergy safety, and grocery integrations.
- Wearable/biometric integrations, health scores, sleep/recovery inference, diagnosis, or treatment-like advice.
- Bank aggregation, automatic money movement, credit reports, investment advice, bill negotiation, or subscription cancellation.
- Social feeds, public comparisons, complex gamification, large meditation/audio libraries, team collaboration, numerous third-party integrations, or autonomous calendar agents.
- Multi-module “everything app” breadth before one loop is useful and repeatedly used.

These deferrals are a time, data-sensitivity, accuracy, and operational-risk judgment for a one-month build. Revisit only with specific user evidence and an appropriate safety/security plan.

## Initial validation and acceptance plan

Before choosing an MVP, interview representative target users and test a clickable or paper prototype. Record consent and anonymize notes. Ask about actual recent behavior and workarounds rather than pitching the product.

For whichever candidate loop is selected, define measurable acceptance criteria such as:
- A first-time user can complete the core loop without a tutorial and understand what is saved.
- The user can revise a proposed plan before it changes their calendar/tasks.
- A missed or partial item can be recovered without losing history or triggering shame language.
- A weekly summary shows its date range and source records and makes no unsupported causal claim.
- A user can export and delete their own data, with verified behavior.
- Core tasks work at mobile and desktop widths with keyboard and screen reader review.

These are proposed criteria; select thresholds and methods after initial user research. Do not claim usability, accessibility, privacy, retention, or health outcomes until measured.

## Research limitations and interpretation

- Vendor pages describe current advertised features, often with plan, platform, or regional limits. The product pages do not establish feature quality, usage, market share, or user satisfaction.
- The scan covers representative products in overlapping categories, not every large company or every available feature.
- Feature similarity is not a moat. Vaidyantra should validate a specific unmet workflow and execute it better for a defined user.
- Do not reproduce competitors’ branding, proprietary content, copy, or assets. Use feature-level descriptions only.
- Revisit this scan before implementation/release because products change.

## Project constraints and lifecycle

- Start from this repository’s empty baseline; do not bring in unrelated prior project materials.
- Keep the first release small enough to build and demonstrate within the one-month challenge.
- Preserve truthful commits and document decisions as they happen.
- Use Codex prospectively; evidence describes only work actually completed for Vaidyantra.
- Keep real personal health, mood, financial, and journal data out of public artifacts.
- Any AI must be optional, transparent, and non-clinical; no diagnosis, treatment, prescription, or professional financial advice.
- No paid service, hosting plan, or API budget is authorized by this brief.
- Follow the challenge stages: Understand, Plan, Build, Test, Review, Document, Ship, Automate.

## Repository practices

- Update the README after every 2–3 meaningful improvements and at major milestones.
- Explain problem, current status, verified setup, demo, architecture, checks, contribution path, requirements and evidence.
- Use accurate GitHub description/topics and natural search language; no keyword stuffing or unsupported claims.
- Keep requirements, roadmap, evidence, and implementation status aligned.
- Verify setup from a clean checkout; add stack-appropriate automated checks.
- Use focused commits and never fabricate implementation, research, tests, or Codex evidence.

## Open decisions

- Confirm official challenge date, deadline, eligibility, evidence limits, and organizer rules.
- Select target user/problem and approve one MVP loop.
- Choose architecture, stack, hosting, and privacy model only after defining scope.
- Confirm license, attribution, third-party asset requirements, data retention, consent, and redaction.
