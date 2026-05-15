package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var (
	serverURL string
	outputFmt string
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "chk",
		Short: "CHKeeper - ClickHouse 集群管理工具",
		Long:  `CHKeeper 是一个全生命周期的 ClickHouse 集群运维平台`,
	}

	rootCmd.PersistentFlags().StringVarP(&serverURL, "server", "s", "http://localhost:8080", "API server地址")
	rootCmd.PersistentFlags().StringVarP(&outputFmt, "output", "o", "table", "输出格式: table/json")

	// cluster
	clusterCmd := &cobra.Command{Use: "cluster", Short: "集群管理"}
	clusterAddCmd := &cobra.Command{
		Use:   "add",
		Short: "添加集群",
		Run: func(cmd *cobra.Command, args []string) {
			name, _ := cmd.Flags().GetString("name")
			hosts, _ := cmd.Flags().GetString("hosts")
			user, _ := cmd.Flags().GetString("user")
			pw, _ := cmd.Flags().GetString("password")
			body, _ := json.Marshal(map[string]string{
				"name": name, "hosts": hosts, "user": user, "password": pw,
			})
			printResult(apiPost("/api/v1/clusters", string(body)))
		},
	}
	clusterAddCmd.Flags().StringP("name", "n", "", "集群名称")
	clusterAddCmd.Flags().StringP("hosts", "H", "", "主机列表")
	clusterAddCmd.Flags().StringP("user", "u", "default", "用户名")
	clusterAddCmd.Flags().StringP("password", "p", "", "密码")
	clusterCmd.AddCommand(
		&cobra.Command{Use: "list", Short: "列出集群", Run: func(cmd *cobra.Command, args []string) { printResult(apiGet("/api/v1/clusters")) }},
		clusterAddCmd,
	)

	// inspect
	inspectCmd := &cobra.Command{Use: "inspect", Short: "SQL 巡检"}
	inspectCmd.AddCommand(
		&cobra.Command{Use: "run [cluster_id]", Short: "执行巡检", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiPost("/api/v1/clusters/"+args[0]+"/inspect/run", `{"mode":"manual"}`)) }},
		&cobra.Command{Use: "findings [cluster_id]", Short: "查看发现", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiGet("/api/v1/clusters/" + args[0] + "/inspect/findings")) }},
	)

	// scale
	scaleCmd := &cobra.Command{Use: "scale", Short: "扩容管理"}
	scaleCmd.AddCommand(
		&cobra.Command{Use: "suggest [cluster_id]", Short: "扩容建议", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiGet("/api/v1/clusters/" + args[0] + "/scale-up/suggestions")) }},
	)

	// metrics
	metricsCmd := &cobra.Command{Use: "metrics", Short: "监控指标"}
	metricsCmd.AddCommand(
		&cobra.Command{Use: "get [cluster_id]", Short: "获取指标", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiGet("/api/v1/clusters/" + args[0] + "/metrics")) }},
	)

	// rebalance
	rebalanceCmd := &cobra.Command{Use: "rebalance", Short: "数据均衡"}
	rebalanceCmd.AddCommand(
		&cobra.Command{Use: "detect [cluster_id]", Short: "偏斜检测", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiPost("/api/v1/clusters/"+args[0]+"/rebalance/detect", "{}")) }},
	)

	// workload
	workloadCmd := &cobra.Command{Use: "workload", Short: "资源隔离"}
	workloadCmd.AddCommand(
		&cobra.Command{Use: "tree [cluster_id]", Short: "Workload 树", Args: cobra.ExactArgs(1),
			Run: func(cmd *cobra.Command, args []string) { printResult(apiGet("/api/v1/clusters/" + args[0] + "/workloads/tree")) }},
	)

	rootCmd.AddCommand(clusterCmd, inspectCmd, scaleCmd, metricsCmd, rebalanceCmd, workloadCmd)
	rootCmd.Execute()
}

func apiGet(path string) map[string]interface{} {
	resp, err := http.Get(serverURL + path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	return result
}

func apiPost(path, body string) map[string]interface{} {
	resp, err := http.Post(serverURL+path, "application/json", strings.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	return result
}

func printResult(data map[string]interface{}) {
	if outputFmt == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(data)
		return
	}
	b, _ := json.MarshalIndent(data, "", "  ")
	fmt.Println(string(b))
}
