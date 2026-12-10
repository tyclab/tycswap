# Login ownership and refresh tokens

Read for this topic; paths below are relative to the repository root unless stated otherwise.

A login lives on one machine. Every OAuth refresh rotates the refresh token, so a copied
store or an exported account survives one refresh: the machine that refreshes first keeps
the login and the other shows `re-login needed — refresh token dead`. A second machine
gets its own `tycswap add --login`; export/import moves a login, it does not share it.

Agy is the exception: Google keeps the refresh token on a refresh (measured 2026-12-10 with
agy 1.5.28), so an older copy still refreshes. tycswap reads Agy quota on a copy of the
login and never writes the live login that a running `agy` owns. A refreshed copy goes to
the account's stored login when it expires later; the active account's read takes whichever
of the two expires later, so an idle `agy` costs one refresh per token lifetime.
