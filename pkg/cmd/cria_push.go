// Cria: Built on Vikunja.
// Copyright 2026-present Cria contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package cmd

import (
	"fmt"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/spf13/cobra"
)

func init() {
	criaCmd.AddCommand(criaPushKeysCmd)
	rootCmd.AddCommand(criaCmd)
}

var criaCmd = &cobra.Command{
	Use:   "cria",
	Short: "Cria's own commands",
}

var criaPushKeysCmd = &cobra.Command{
	Use:   "push-keys",
	Short: "Make a new pair of VAPID keys for push notifications",
	Long: `Makes a new pair of VAPID keys and prints them as the two environment
variables Cria reads them from. Nothing is saved: put them into the server's
configuration yourself, and keep the private key secret.

A browser's subscription only works with the keys it was made with. After the
server's keys change it drops the subscriptions made with the old ones, and
browsers subscribe again the next time the app is opened.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		private, public, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "VIKUNJA_CRIA_PUSH_VAPID_PUBLICKEY=%s\nVIKUNJA_CRIA_PUSH_VAPID_PRIVATEKEY=%s\n", public, private)
		return err
	},
}
