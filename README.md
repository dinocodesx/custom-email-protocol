# Custom Email Message Protocol (CEMP)

A lightweight, JSON-based email protocol designed as a modern alternative to SMTP, featuring built-in anti-spam measures via Proof-of-Work (PoW).

## Overview

CEMP is a stateful, connection-oriented protocol for transmitting electronic mail. Unlike SMTP's plain-text command structure, CEMP uses structured JSON messages for every step of the handshake, making it easier to parse and extend.

### Key Features
- **JSON Protocol:** Every message is a valid JSON object.
- **PoW Anti-Spam:** Requires clients to solve a computational puzzle (SHA-256) before the server accepts a recipient address.
- **Modular Architecture:** Separated into clean packages for server, client, storage, and protocol definitions.
- **Thread-Safe:** Memory storage handles concurrent connections safely.

## Protocol Handshake

The protocol follows a strictly ordered sequence:
1.  **HELLO:** Client identifies itself and negotiates protocol version.
2.  **MAIL_FROM:** Client identifies the sender.
3.  **MAIL_TO:** Client identifies the recipient and provides a **Proof-of-Work** solution.
4.  **DATA:** Client signals intent to send content.
5.  **EMAIL_CONTENT:** Client sends the subject and body.
6.  **END_DATA:** Client signals completion; Server processes and closes connection.

## Project Structure

- `pkg/protocol`: Message types, constants, and JSON serialization logic.
- `pkg/server`: The TCP server implementation and state machine.
- `pkg/client`: A high-level library to send emails via CEMP.
- `pkg/pow`: SHA-256 based Proof-of-Work generation and verification.
- `pkg/storage`: In-memory storage for users and their inboxes.
- `internal/demo`: A runnable demonstration of a server-client interaction.

## Getting Started

### Prerequisites
- Go 1.16 or higher

### Running the Demo
```bash
go run internal/demo/main.go
```

## Anti-Spam (Proof-of-Work)
Spam prevention is built directly into the `MAIL_TO` phase. The client must find a nonce such that `SHA256(nonce:timestamp:recipient)` starts with a specific number of zeros. This makes sending bulk mail computationally expensive for spammers while remaining trivial for legitimate users.
