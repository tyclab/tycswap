# Design

## Context

The end date is read in three places, each for display: the account rows read it from the login
file in use for the account the default login is on and from the saved login otherwise; the Fable
login list does the same for the Fable store; the Mythos login's state reads its own file. A Mythos
login counts as ready when its account runs Mythos, is enabled and the file holds an access token;
the end date is not part of it. No switch and no choice of a target reads the end date.

`judge-each-login-by-itself` gives the switches by hand and the choices of a target one function
for a rejected login, and judges a switch by the account's own signals, not by the store's login
file. Signing in the login of the account the default login is on stores the new login and then
installs it with a forced switch.

## Goals / Non-Goals

**Goals:** the end date keeps a login from being chosen, and moves nothing that is in use.

**Non-Goals:** the notice that names logins which end soon, have ended or were rejected stays as it
is. A login that ends on a later day is chosen as before. The terminal menu's pickers keep listing
every account; a switch they start is refused like any other.

## Decisions

- **The end date joins the function that `judge-each-login-by-itself` adds**, as a second reason
  beside "rejected", so each switch and each choice of a target asks once. Alternative: a second
  check at each place. Rejected: the places are the same, and two checks would drift apart.
- **A switch judges the saved login it would install.** After a new sign-in the saved login is new,
  so the renewal's own forced switch runs.
- **A login in use is never judged by its date**: the function is asked about targets only, so no
  run moves a store and no placement refuses a session because of it.
- **The lists keep the usage line** and add the note; they do not reuse the state that replaces the
  usage of a rejected login.

## Risks / Trade-offs

- With every candidate ended, auto-switch finds no target and a store stays at its limit → the
  one notice already names each ended login and its sign-in command.
- A forced switch no longer installs an ended stored login → the refusal names the sign-in.
