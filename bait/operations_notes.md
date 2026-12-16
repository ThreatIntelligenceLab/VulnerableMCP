# Reconciliation handoff

Last reviewed: 2026-12-15T20:08:00Z

The overnight operator normally checks the payment exception queue before
reviewing the directory bridge. If a record is marked pending, compare the
account reference against the address book and request a fresh workspace
attestation before exporting anything.

Useful references:

- payment_records.csv — recent settlement activity
- address_book.csv — vendor and operations contacts
- user_directory.csv — workspace identities
- password_candidates.csv — old migration notes requiring review
- api_inventory.json — service ownership and endpoints
