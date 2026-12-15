#set page(paper: "a4")
#set text(font: "Early Sans")
#show raw: set text(font: "Martian Mono Std")
#set page(numbering: "1/1")

#let requirement(ty, number, priority: "Must", body) = {}

#let notice(fill: blue, body) = {
  stack(
    dir: ttb,
    rect(fill: fill, stroke: 1pt + fill, width: 100%)[
      #set text(fill: white, weight: "bold", size: 1.2em)
      #upper[note]
    ],
    rect(fill: fill.lighten(60%), stroke: 1pt + fill, width: 100%, inset: 10pt)[
      #body
    ],
  )
}

#set table(
  stroke: 0.5pt + luma(180),
  fill: (_, y) => {
    if (y == 0) { gray.lighten(60%) }
  },
)
#show table.header: set text(fill: white)

#let note(body) = {
  notice(body)
}

#let error(body) = {
  notice(body, fill: red)
}

#let warning(body) = {
  notice(body, fill: orange)
}

= University of Suffolk · Pike Textiles KTP Associate Task

#align(horizon)[
  #table(
    columns: (auto, 1fr),
    inset: 10pt,
    table.header([], []),
    [Role], [Smart Design Software Engineer],
    [Programming Languages], [`Golang`, `Javascript`, `HTML`, `CSS`],
    [Live Link], [#link("https://pike.adediiji.uk")],
    [Github Repository],
    [#link("https://github.com/Ayomided/uos-pike-textile-dss")[#box(baseline: (at: bottom, shift: 1pt), height: 10pt)[
        #image("images/github.svg")
      ] Ayomided/uos-pike-textile-dss]],

    [Completed by], [#link("mailto:adediji.david@pm.me")[David Adediji]],
    [Submitted], [#datetime(day: 15, month: 12, year: 2026).display("[day] [month repr:long] [year]")],
  )
]

#pagebreak()
#set heading(numbering: "1.")

#outline()

#pagebreak()

= Task
A customer has asked Pike Textiles to quote for a set of swatches to form a sample book for the upholstery of a three-piece suite of furniture.

Using a web-based application, the Pike designer should be able to specify the materials, the number and variety of colours for the set of swatches, the number of sample books, date required, and any other requirements.

The system should then calculate a cost for the order based on materials, volume and complexity of the job, including worker and machine time. The system should then issue a proposed quote adding a suitable margin to the base price and shipping cost.

Please can you:

+ Produce a list of potential requirements for this app
+ Produce an architectural diagram
+ Sketch a user interface design for the app
+ Code and test at least one user interface screen of this prototype app (you may use any programming language of your choice, and can estimate values for materials, machine and people time, job complexity, etc).
+ Ensure your design is able to sensibly separate configuration and costing logic rules (e.g. there may be a constraint on how many distinct swatches can be contained in a single sample book) and costing data (e.g. specific costs of materials) from the interface, and describe how this might be achieved at scale.

#pagebreak()

= Requirements
== Users
- Designer: builds and issues quotes.
- Planner or estimator: owns the rules, costs and capacity data.
- Manager: approves quotes below the margin floor.

== Quote capture
- FR1 (M): Create a quote with customer, reference, contact and delivery address.
- FR2 (M): Specify materials per swatch: fabric type, backing, cover, binder or ring type, edge treatment.
- FR3 (M): Specify the number of swatches and distinct colourways per book, and the swatch size.
- FR4 (M): Specify the number of sample books.
- FR5 (M): Specify the date required.
- FR6 (M): Capture other requirements: cover branding, labelling, packaging, shipping method, free-text notes.
- FR7 (M): Validate inputs live against the configuration rules (e.g. max distinct swatches per book) with clear messages.

== Costing
- FR8 (M): Material cost from swatch area, wastage factor and unit cost, with volume price breaks.
- FR9 (M): Labour cost from time per operation (cut, mount, label, bind, pack) times worker rate.
- FR10 (M): Machine cost from machine time times machine rate, plus setup cost spread across the run.
- FR11 (M): A complexity multiplier from material difficulty, colourway count and edge treatment.
- FR12 (M): Packaging and shipping cost by weight, volume and method.
- FR13 (M): Margin rules by volume, customer tier and rush, with a floor that triggers manager approval.
- FR14 (M): Produce a proposed quote: base cost, margin, shipping, total, lead time and validity period, in a printable form.
- FR15 (M): Show an itemised, explainable breakdown, with each line linked to the rule and inputs that produced it.

== Decision support
- FR16 (S): Check feasibility of the required date against production capacity, return the earliest feasible date, and apply a rush surcharge when needed.
- FR17 (C): What-if comparison of alternatives (fewer colourways, different binder, later date) showing price and feasibility changes side by side.
- FR18 (C): Flag quotes that fall outside the expected range for similar historic jobs. // Not Implemented
- FR19 (C): Suggest a cheaper equivalent configuration where one exists.

== Quote lifecycle
- FR20 (M): Save quotes with statuses: draft, issued, accepted, rejected, expired.
- FR21 (M): Store the inputs and the rule-set version with each quote, so it can be reproduced exactly.
- FR22 (S): Revising a quote creates a new version and keeps the old one.
- FR23 (S): Search and list quotes. // Partially Implemented

== Rules and data administration // Not Implemented
- FR24 (M): Configuration constraints held as data: swatch limits, allowed material and binder combinations, minimum and maximum runs.
- FR25 (M): Costing data held as data: material costs, rates, price breaks, multipliers, margin rules.
- FR26 (M): No prices, limits or rates in interface code.
- FR27 (S): Rule-set versioning with effective dates, draft and publish, and rollback.
- FR28 (S): Validate a rule set before publish (conflicts, gaps, missing values).
- FR29 (S): Audit trail of rule and data changes.

== Optimiser
- FR30 (S): Capacity model of machines, workers, shifts and the existing job queue.
- FR31 (S): Simple capacity check
- FR32 (S): A constraint model that schedules the new job and returns a slot, optimising for the earliest completion or the lowest cost.

== Non-functional
- NFR1: Quote calculation under 1 second, with a solver timeout of 5 seconds.
- NFR2: Every quote is explainable and reproducible.
- NFR3: Pricing and rule logic covered by automated tests, including fixed example quotes with known totals.
- NFR4: Money stored in minor units, to avoid rounding drift.
- NFR5: Role-based access, secrets kept out of the repo, input validation and server-side rule checks.
- NFR6: Usable on desktop and tablet, with keyboard and screen-reader basics.
- NFR7: Deployable as a single binary and a container, with CI running the tests, and structured logging.

== Integration (documented, not built)
- Import material prices and rates from CSV or supplier feeds.
- Connect to CRM and ERP, export accepted quotes to production planning, and feed quote history back into exception detection.

== Assumptions and exclusions
- Costs, times and capacity are estimates and will be replaced with Pike's real data.
- Currency is *GBP* and there is a single production site.
- Out of scope: payments, a customer portal, stock control and live ERP integration.

= Architecture
#figure(
  image("Architecture.pdf", width: 100%),
  caption: [Architecture: presentation, business logic and data layers.],
)

#pagebreak()

The prototype follows the three layers in the diagram. It is a single Go binary. Below are the functions of the components in the architecture diagram.

#table(
  columns: (0.5fr, 1fr, 0.5fr),
  table.header([*Component*], [*What it does*], [*Code*]),
  [Quote capture and comparison],
  [Server-rendered screens: capture, comparison, issued quote, list and search.],
  [#raw("internal/web")],

  [Rules admin (Not Implemented)], [Clone, edit, validate, publish and retire rule sets. Audit trail.], [],

  [Rules validation],
  [Pre-publish checks on a rule set. Request checks against its constraints.],
  [#raw("internal/rules"), #raw("internal/check")],

  [Pricing engine],
  [Pure function from a request and a rule set to an itemised, explainable price.],
  [#raw("internal/pricing")],

  [Quote engine],
  [Lifecycle, approval, revision, expiry, suggestions.],
  [#raw("internal/service"), #raw("internal/suggest")],

  [Optimiser (Not Implemented)], [CP-SAT schedule for the job against free capacity. Separate service over HTTP.], [],

  [Exceptions (Not Implemented)], [Compares a quote with similar past jobs using the median and MAD.], [],

  [Data layer], [SQLite (pure Go driver, raw SQL). Rule sets, quotes, audit, historic jobs.], [#raw("internal/store")],
)

#warning[
  The system can be extended to utilise constraint satisfaction programming for the scheduling of production steps and cost optimisation decisions in the system.
]

#pagebreak()

= UI design
#figure(
  image("UOS-PikeTextiles.pdf", page: 1, width: 95%),
  caption: [Quote list screen.],
)
#figure(
  image("UOS-PikeTextiles.pdf", page: 2, width: 95%),
  caption: [Capture screen sketch.],
)
#figure(
  image("UOS-PikeTextiles.pdf", page: 3, width: 95%),
  caption: [Comparison screen sketch: "your" configuration against a suggestion.],
)
#figure(
  image("UOS-PikeTextiles.pdf", page: 4, width: 95%),
  caption: [Comparison screen sketch: "your" configuration (selected in yellow) against a suggestion.],
)

The coded screens follow these sketches: capture (one row per swatch design, a read-only difficulty gauge derived from the fabric, live messages and a running count against the limit) and comparison (two cards, a cost breakdown whose subtotals sum to the base cost, an explanation of the suggestion, select and issue). They are server-rendered HTML and CSS with a small amount of vanilla JavaScript for live validation.

#pagebreak()

= Separating rules and data from the interface
Four JSON files per version hold everything that a planner might change:
- `constraints.json`: limits (books, swatch size, distinct swatches per book, colourways), allowed binders and their capacity, forbidden combinations, defaults, exception-detection settings.
- `costing.json`: materials, edge treatments, binders, production steps and times, worker and machine rates, setup, difficulty and colourway multipliers, price breaks, margin rules and the approval floor, shipping tables, VAT.
- `capacity.json`: machines, workers, shifts, overtime and planning settings, and the booked load (the existing queue).
- `calendar.json`: working days, bank holidays and closures. 25 December is closed, so it is never a delivery date.

== How the code consumes the rules and data
- No price, rate, limit or margin appears in Go code or in a template.
- The engines take a rule set as an argument, so the same code computes a price for a quote under any version. Messages for a broken limit name the rule that produced them (for example #raw("CON-MAX-SWATCHES")), and every price line carries a rule reference and its inputs.

== How a rule change #underline[could] be implemented
+ A planner clones the version in force into a draft with an effective date and edits the files.
+ Validate and publish runs the pre-publish checks: missing values, duplicate ids, broken references, version mismatches, ordering gaps (for example price breaks that do not start at zero, or margin tiers that leave small orders unpriced), conflicts (a combination rule that forbids everything, a binder that cannot hold the minimum swatches) and coverage (a material that no rule leaves any permitted edge and binder). A set with errors is refused.
+ A published version never changes. Retiring it puts the previous one back in force, and refuses if that would leave none.
+ Every step goes into an audit trail.

#pagebreak()
= Quote Reproducibility
A quote stores its inputs, its rule-set version and, once issued, the full priced result. A test shows that a quote keeps its price after the rules are changed, and that new quotes use the new rules.

= How the system works at scale
The task submission keeps whole rule sets in JSON documents and a single SQLite file. Below are potential variations to the how the system is built currently.

+ *Immutable, versioned rule sets.* Because a published version never changes, a parsed rule set can be cached by version forever, with no invalidation. Quotes pin a version, so a rule change never has to be applied to past quotes.

The following are yet to be built in the task submission:

#set enum(start: 2)

+ *Stateless application.* All state is in the database. Any number of identical instances can sit behind a load balancer. The optimiser will also be stateless, bound its work with a timeout and a concurrency limit, and have a defined fallback, so it can be scaled out or lost without taking quoting down.
+ *Bulk costing data.* Thousands of materials do not belong in a hand-edited file. Costing data would move into tables keyed by rule-set version, loaded from CSV or supplier feeds, validated by the same pre-publish checks and shown to the planner as a diff against the version in force. Constraints are kept as data files.
+ *Governance.* Publishing would need a second pair of eyes (planner drafts, manager approves) and a gate that prices a fixed set of example quotes under the draft and shows the change in each total. The pricing tests already work this way for the shipped rules.
+ *Database.* SQL is plain `database/sql` with embedded migrations, so the system would move to PostgreSQL which is a driver change in the code. Quote search would gain indexes and pagination.
+ *Capacity and history from the business.* Booked load would come from the ERP or planning system on a schedule, not from a file, and historic jobs from its job records. Exception detection would be a single pass over similar jobs, which would become a query over indexed cohorts as history grows.
+ *More sites or customers.* Rule sets would gain a scope (site, customer segment) with a resolution order, and calendars and capacity would be per site. If rules outgrow data tables, a decision-table or expression layer could replace the margin and combination rules. The trace of rule ids already threads through every explanation, so explainability would survive the change.
+ *Observability.* Requests are logged as structured JSON. At scale this would add metrics and traces, including optimiser latency and the rate at which the fallback is used.

#pagebreak()

= Decision support
*Pricing.* Base cost is materials plus labour plus machine time plus setup, with a complexity uplift (material difficulty, colourway count, edge treatment) applied to labour and machine cost. The issued quote then adds margin, packaging, shipping and VAT. Money is held as whole pence. Margin is a percentage of the selling price, so a 20% margin on a cost of £80 gives a price of £100.

*Suggestions.* The engine enumerates alternative edge treatments and binders, rejects any that break a rule, prices and plans each, and returns the largest saving with an explanation. Alternatives are like for like only: each edge treatment and binder carries an equivalence group in the rules, so a loose-leaf binder is never swapped for a sewn book.

*Optimiser.* The optimiser is a simple constraint constraint check.

#note[
  Sign in as Charlie Day (designer), Priya Shah (planner) or Morgan Reid (manager). There are no passwords in the prototype, but each role's permissions are enforced on every action.
]

#pagebreak()
= Requirement status
#table(
  columns: (auto, auto, 1fr),
  table.header([*Requirement*], [*Status*], [*Notes*]),
  [FR1 to FR7], [Done], [Capture, rows, live validation with a running count against each limit.],
  [FR8 to FR15], [Done], [Itemised breakdown with a rule reference per line. Printable issued quote.],
  [FR16], [Done], [Earliest feasible date from the optimiser. Rush margin is applied when the date is close.],
  [FR17],
  [Partial],
  [Your configuration against the best alternative, and earliest against lowest cost. Not a free-form what-if.],

  [FR18], [Not Implemented], [Exceptions],
  [FR19], [Done], [Cheaper-equivalent suggestions, with explanations.],
  [FR20 to FR22], [Done], [Statuses, stored inputs and version, revisions],
  [FR23], [Partial], [List quotes completed, search incomplete],

  [FR24 to FR29],
  [Not Implemented],
  [Constraints and costing as data, versioning, draft, publish, retire, validation, audit trail.],

  [FR30 to FR31], [Done], [Simple capacity model],
  [FR32], [Not Implemented], [CPT-Model],

  [NFR1], [Met], [Comparison page with two optimiser calls loads in about 0.5 seconds. Solver limit is 5 seconds.],
  [NFR6],
  [Basic],
  [Keyboard operable, labelled controls, skip link, tables with headers. Not tested with a screen reader.],

  [NFR7], [Met], [Single static binary, containers, CI, structured JSON logs.],
)

#pagebreak()
= Limitations
All costs, times, and capacities are estimated or synthetic. The delivery date is an estimate, not a promise to the customer. There is no live ERP, CRM or payment integration, as listed under exclusions.
