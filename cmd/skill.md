---
name: serial
description: "Talk to serial ports and USB-serial devices with the serial CLI. Use when the user wants to find or identify a serial port (/dev/ttyUSB*, /dev/ttyACM*), send a command to a device and read its reply, watch or capture device output, read or set modem signals (CTS, DSR, DCD, RI, RTS, DTR), or reset a hung USB-serial adapter."
allowed-tools: Bash(serial *)
---

# Serial CLI

Pass `--json` to every `serial` command that prints data. It is the
machine-readable form, and it keeps interactive commands out of the way.

`serial <command> --help` lists flags and examples. This document covers what
`--help` cannot tell you: which command fits which job, and how real hardware
behaves.

A port is a path (`/dev/ttyUSB0`) or a bare name (`ttyUSB0`).

## Finding the device

```bash
serial list --json            # every port with USB vendor/product, serial number, interface
serial info ttyUSB0 --json
```

Identify a device by `serial_number` plus `interface_number`. The ttyUSB number
shifts when adapters are re-plugged or reset. Dual-port adapters (FT2232,
CP2105) show up as two ports with the same serial number and different
interfaces.

## Request and reply

Every command opens the port, does its work, and closes it. A reply that
arrives between two commands is lost, so send and read in one call:

```bash
serial send ttyUSB0 'AT\r' -e --until 'OK\r\n' --json
```

- Data goes out byte-exact. Most devices act only on a line terminator: add it
  with `-e` and `\r`, `\n` or `\r\n`. A silent device often means the wrong
  terminator: `\r` suits AT-style modems, `\n` or `\r\n` suits shells and
  line-based firmware.
- `--until` with the protocol's end marker (`OK\r\n`, a `> ` prompt) returns
  the moment the reply is complete, and exits non-zero when it never arrives.
  `--read` alone stops after 500ms of silence, which cuts off a reply that
  pauses longer than that mid-way. Raise `--idle` past the longest pause, and
  `--wait` past the whole reply.
- Binary protocols: `--hex` for the request, `--bytes N` for a fixed-length
  response.
- In JSON, the reply's `hex` is exact. `data` is text, and any byte that is not
  valid UTF-8 comes out as U+FFFD, so read binary replies from `hex`.

## Reading output

```bash
serial read ttyUSB0 --wait 10s --json                 # bounded, default 5s
serial read ttyUSB0 --until 'login:' --wait 60s
serial capture ttyUSB0 out.log --duration 5m --json   # long runs to a file
```

When a read ends with no bytes and reason `timeout`, nothing arrived. Check
three things: the baud rate (`-b`, default 115200), whether the device needs a
command first, and the wiring. Garbled characters almost always mean the wrong
baud rate.

Give every long-running command a bound. `listen` runs until interrupted;
`capture` and `monitor` run until interrupted unless given `--duration`.
`connect` is an interactive terminal for humans and refuses to run without one.

## Modem signals

```bash
serial signals ttyUSB0 --json                               # cts dsr ri dcd rts dtr
serial rts ttyUSB0 low --json
serial monitor ttyUSB0 --signals cts --duration 10s --json  # one JSON event per line
```

- Opening a port asserts DTR and RTS. That is Linux driver behaviour, so
  `serial rts ttyUSB0 low` only lasts until the next command opens the port.
- On many dev boards (ESP32, Arduino) DTR and RTS are wired to reset and
  bootloader pins. Confirm with the user before toggling them on a device you
  have not identified.

## Flow control

`--flow-control cts` is for devices that gate input on CTS, such as NeoCortec
mesh modules. RTS is asserted automatically. A write waits for a CTS window and
can block for up to `--timeout` (default 5s), so raise it for devices whose
windows are seconds apart.

## Access problems

- "permission denied" on open: the user is not in the `dialout` (or `uucp`)
  group. Tell the user; do not work around it with sudo.
- Missing or split output: the port is not opened exclusively, so another
  reader (a running `listen`, screen, ModemManager) takes some of the bytes.
  `fuser -v /dev/ttyUSB0` shows who holds it.

## Recovering a hung adapter

```bash
sudo serial reset ttyUSB0
sudo serial reset --serial FT123456
```

This needs root and the `usbreset` utility, so ask the user before running it.
The adapter re-enumerates, possibly under a new ttyUSB number. Find it again
with `serial list --json` and match on `serial_number`.
