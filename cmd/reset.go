/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"errors"
	"fmt"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

// resetCmd represents the reset command
var resetCmd = &cobra.Command{
	Use:   "reset <port|serial>",
	Short: "Reset a USB serial device",
	Long: `Perform a USB-level reset on a serial device. This can recover devices
that are hung or unresponsive without physically unplugging them.

The device will re-enumerate after reset, which may cause the port path
to change (e.g., /dev/ttyUSB0 might become /dev/ttyUSB1). Use serial
numbers to reliably identify devices after reset.

Requirements:
- usbreset utility must be installed (from usbutils package)
- Root/sudo permissions required for USB operations

Examples:
  sudo serial reset /dev/ttyUSB0          # Reset by port path
  sudo serial reset --serial NC7ILXW1    # Reset by serial number`,
	Args: func(cmd *cobra.Command, args []string) error {
		serialFlag, _ := cmd.Flags().GetString("serial")
		if serialFlag == "" && len(args) != 1 {
			return errors.New("requires either a port path argument or --serial flag")
		}
		if serialFlag != "" && len(args) > 0 {
			return errors.New("cannot specify both port path and --serial flag")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		if !serial.IsUSBResetAvailable() {
			return errors.New("usbreset utility not available (install the usbutils package)")
		}

		serialFlag, _ := cmd.Flags().GetString("serial")

		var target string
		var err error
		if serialFlag != "" {
			target = serialFlag
			err = serial.ResetUSBDeviceBySerial(serialFlag)
		} else {
			target = resolvePort(args[0])
			err = serial.ResetUSBDevice(target)
		}
		if errors.Is(err, serial.ErrUSBInfoNotAvailable) {
			return fmt.Errorf("%s does not appear to be a USB device: %w", target, err)
		}
		if err != nil {
			return fmt.Errorf("reset %s: %w", target, err)
		}

		if jsonOutput {
			return printJSON(cmd.OutOrStdout(), map[string]any{"target": target, "reset": true})
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Reset %s; the device will re-enumerate and its port path may change\n", target)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(resetCmd)

	resetCmd.Flags().StringP("serial", "s", "", "Reset device by serial number")
}
