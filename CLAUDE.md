# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go package for serial communication (`github.com/allbin/serial`) using Go 1.25.1. The project emphasizes clean, DRY code following Go best practices and idiomatic patterns.

## Development Commands

### Code Quality

- `go fmt ./...` - Format all Go files (required before commits)
- `go vet ./...` - Run static analysis
- `go build` - Build the package
- `go test ./...` - Run all tests
- `go test -v ./...` - Run tests with verbose output
- `go test -race ./...` - Run tests with race detection

### CLI Development and Testing

- **Prefer `go run` for development** - Use `go run ./cmd/serial <command>` instead of building first
- `go run ./cmd/serial list` - List all available serial ports
- `go run ./cmd/serial list --table` - Display ports in styled table format
- `go run ./cmd/serial list --filter usb` - Filter by port type (usb, standard, arm, all)
- `go run ./cmd/serial --help` - Show all available commands and options

### Module Management

- `go mod tidy` - Clean up module dependencies
- `go get <package>` - Add new dependencies
- `go mod download` - Download dependencies

### CLI Development (Cobra)

- **ALWAYS use `cobra-cli` to add commands and subcommands** - Never create Cobra commands manually
- `cobra-cli add <command>` - Add a new command to the CLI
- `cobra-cli add <subcommand> -p <parentCommand>` - Add a subcommand to an existing parent command
- All CLI code goes in the `cmd/` directory following Cobra conventions
- Use the library functions from the root package in CLI commands
- Every command needs `Long` and `Example`, returns errors from `RunE` (root prints them), and honours the global `--json` flag when it prints data
- Commands that open a port for I/O use `addPortFlags`/`portOptions` and `resolvePort` from `cmd/helpers.go`; bounded reads go through `readStream` in `cmd/reader.go`

### Agent Skill

- `cmd/skill.md` is the agent skill, embedded in the binary and installed by `serial install skill`
- It covers what `--help` cannot: which command fits which job, hardware gotchas. Leave flag listings to `--help`
- Update `cmd/skill.md` when commands or behaviour change, then run `go run ./cmd/serial install skill`

## Architecture Principles

- **Clean Code**: Follow DRY principles, avoid code duplication
- **Idiomatic Go**: Use Go conventions and patterns
- **Best Practices**: Proper error handling, clear interfaces, good separation of concerns
- **Serial Communication Focus**: Design APIs around common serial port operations (open, read, write, configure)

## Code Standards

- All code must be formatted with `go fmt`
- Use meaningful variable and function names
- Implement proper error handling with descriptive messages
- Write tests for all public APIs
- Follow Go naming conventions (exported vs unexported)

## Development Workflow

- **Always read README.md first** - Check the current project status and implementation roadmap before starting any work
- **Update README.md when making progress** - If you complete features, fix issues, or make changes that affect the project status, update the README.md to reflect current state
- **Track progress in README.md** - Use the implementation status sections to show what's completed, in progress, or planned for future
- **Never use emojis** - Keep all markdown clean and readable without visual noise from emojis

## Session Learnings

### Context Needs

- When user asks "why" about design decisions, consider if they want it changed rather than just explained
- Check all usage sites when changing APIs (library code, CLI commands, tests, docs)

### API Changes

- For type changes involving units/validation (int→Duration, string→enum, etc), proactively address:
  1. Validation requirements for new type
  2. Edge case handling (zero, negative, max values, rounding/precision)
  3. Backwards compatibility or migration concerns
- Present validation options before implementation rather than waiting for follow-up questions
- Include test cases for edge cases when introducing validation

### Response Style

- Provide file:line references when answering questions about existing code
- Execute incremental validation (build, test) after each logical change group
- Skip announcing routine tasks (test updates, doc updates) - just do them
