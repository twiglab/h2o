package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/twiglab/h2o/nab"
)

// versionCmd represents the version command
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "显示版本信息",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("version %s, date %s\n", nab.VERSION, nab.PUB_DATE)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
