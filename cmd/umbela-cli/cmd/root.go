package cmd

import "github.com/spf13/cobra"

// The release workflow sets it to the tag.
var version = "v0.0.4"

var rootCmd = &cobra.Command{
	Use:	"umbela-cli",
	Version: version,
	Short:	"Umbela is a self-hosted photo server focus on Privacy & Security",
	Long:	"Umbela is a personal and secure server that manages photos with local encryption and accessed through Umbela App",
}

func Execute() error{
	return rootCmd.Execute()
}