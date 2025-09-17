package main

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"nekokami0527.com/neko-git-extract/pkg/extractor"
	"nekokami0527.com/neko-git-extract/pkg/utils"
)

var rootCmd = &cobra.Command{
	Use:   "neko-git-extract [URL]",
	Short: ".git泄漏利用工具",
	Long:  `.git泄漏利用工具，就是你想的那种`,
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		url := args[0]
		verbose, _ := cmd.Flags().GetBool("verbose")
		utils.SetVerbose(verbose)
		dumpAll, _ := cmd.Flags().GetBool("dump")
		if err := runExtractor(url, dumpAll); err != nil {
			fmt.Printf("Error: %v\n", err)
			os.Exit(1)
		}
	},
}

func runExtractor(url string, dumpAll bool) error {
	// 创建输出目录
	domain := utils.ExtractDomain(url)
	timestamp := time.Now().Format("200601021504")
	outputDir := fmt.Sprintf("%s_%s", domain, timestamp)

	// 创建提取器
	ext := extractor.New(url, outputDir, dumpAll)

	// 开始提取
	if err := ext.Extract(); err != nil {
		return fmt.Errorf("extraction failed: %w", err)
	}

	fmt.Printf("Extraction completed successfully!\n")
	fmt.Printf("Output directory: %s\n", outputDir)
	return nil
}

func main() {
	rootCmd.Flags().BoolP("verbose", "v", false, "不对，有问题！开启详细日志让我瞅瞅")
	rootCmd.Flags().BoolP("dump", "d", false, "解析所有commit的所有文件，一键梭哈。芜湖起飞")
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
