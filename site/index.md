---
layout: home
title: Postgres Migration Planner
titleTemplate: false

hero:
  name: Postgres Migration Planner
  text: Declare the schema you want as SQL and get a migration plan that names its risks.
  actions:
    - theme: brand
      text: Get started
      link: /get-started
    - theme: alt
      text: View on GitHub
      link: https://github.com/dilame/postgres-migration-planner
---

<div class="landing">

<section class="landing-install">

<!--@include: ../README.md#install-command-->

</section>

<section class="landing-example">

<h2>A schema change, and the plan for it</h2>

<p>The schema is a directory of SQL files. This is the edit, and what <code>pgmp plan</code> prints for a database built from the earlier version. The hazards are marked on the statements that carry them.</p>

<div class="example-panes">
<div class="example-pane">
<p class="example-pane-title">Schema change</p>

<!--@include: ../README.md#example-schema-change-->

</div>
<div class="example-pane">
<p class="example-pane-title">Plan</p>

<!--@include: ../README.md#example-plan-->

</div>
</div>

[Read what the plan shows](/overview)

</section>

<section class="landing-features">
<div class="feature">
<h3>A plan you can read</h3>

PGMP reads your database, compares it with your SQL files and prints the statements that close the difference, ordered by what depends on what.

</div>
<div class="feature">
<h3>Online where PostgreSQL allows it</h3>

Concurrent index builds, constraints added `NOT VALID` and validated apart, and a statement and lock timeout on every statement. [Online techniques](/how-it-works/online-techniques)

</div>
<div class="feature">
<h3>Risks named before anything runs</h3>

Every statement that can lock, lose data, change access or slow the database carries a hazard, and `apply` runs only the ones you allow. [Hazards](/hazards)

</div>
<div class="feature">
<h3>Checked before you see it</h3>

The plan is run on a temporary copy of your schema and compared with your target. A plan that does not reach the target is an error. [Validation](/how-it-works/validation)

</div>
<div class="feature">
<h3>Refusals, not guesses</h3>

A migration that cannot be done safely stops with an error that names the object, and the limits are written down. [Limits](/limits)

</div>
<div class="feature">
<h3>Command line and Go library</h3>

The same planner as a command with three output formats, or as a package that leaves applying the plan to you. [Go library](/using/go-library)

</div>
</section>

</div>
