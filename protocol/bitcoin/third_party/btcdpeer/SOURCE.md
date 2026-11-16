# Controlled btcd peer package

Source: https://github.com/btcsuite/btcd/tree/4f4ea81776d6/peer
Module: github.com/btcsuite/btcd v0.24.3-0.20250318170759-4f4ea81776d6.
Original files (SHA256):

- peer.go: d0670ee45afe8b11c7046e414adf5f3b9360f70cbe2904c1f6df00b77b49a8b4
- doc.go: d2233674cd91eea00892c7842d3015cac1cbb513aef0aafe9519afed2495ce8b
- log.go: 14eb8cc623701e0791ad7de3aaa58083f2877ba55a08447b8ff14072f2c2b8ea

The adjacent LICENSE is copied unchanged from the same public module.
Local changes track startup/negotiation/I/O goroutines, join real shutdown,
provide context-aware bounded completion notification, and cancel startup.
Bitcoin protocol, transaction validation, and cryptography are unchanged.
This package is not sourced through any local reference repository or replace.
Release license review remains a separate project-wide requirement.
