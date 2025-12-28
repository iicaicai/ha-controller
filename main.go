package main

import (
	"context"
	"fmt"
	"log"
	"net/smtp"
	"os"
	"os/exec"
	"text/template"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Config 定义配置结构
type Config struct {
	EtcdEndpoints []string
	PrimaryIP     string
	SecondaryIP   string
	NginxConfPath string
	UserEmail     string
}

// NginxUpstreamTpl Nginx upstream 配置文件模板
const NginxUpstreamTpl = `
# 自动生成的 Upstream 配置
upstream backend_cluster {
    server {{.TargetIP}}:8080;
    keepalive 32;
}
`

// 全局配置变量 (实际生产中建议从环境变量读取)
var config = Config{
	EtcdEndpoints: []string{"127.0.0.1:2379"}, // 容器内连接本地 Etcd
	PrimaryIP:     "192.168.1.101",            // Primary 真实 IP
	SecondaryIP:   "192.168.1.102",            // Secondary 真实 IP
	NginxConfPath: "/etc/nginx/conf.d/upstream.conf",
	UserEmail:     "admin@example.com",
}

func main() {
	log.Println("HA Controller Starting...")

	// 1. 连接 Etcd
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   config.EtcdEndpoints,
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		log.Fatalf("无法连接 Etcd: %v", err)
	}
	defer cli.Close()

	// 2. 初始化：默认先指向 Primary
	log.Println("Initializing Nginx to Primary...")
	if err := switchNginxTraffic(config.PrimaryIP); err != nil {
		log.Printf("Init Nginx failed: %v", err)
	}

	// 3. 开始监听 Primary 的心跳 Key
	// 假设 Primary 服务会不断续租这个 Key，如果服务挂了，Lease 过期，Key 会被删除
	watchKey := "/services/backend/primary/heartbeat"
	secondaryStatusKey := "/services/backend/secondary/status"

	log.Printf("Watching key: %s", watchKey)
	watchChan := cli.Watch(context.Background(), watchKey)

	for watchResp := range watchChan {
		for _, event := range watchResp.Events {
			// 监听 DELETE 事件 (Key 过期或被删除)
			if event.Type == clientv3.EventTypeDelete {
				log.Println("ALERT: Primary heartbeat lost! Checking Secondary...")

				// 4. 检查 Secondary 是否健康
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				resp, err := cli.Get(ctx, secondaryStatusKey)
				cancel()

				isSecondaryHealthy := false
				if err == nil && len(resp.Kvs) > 0 {
					// 假设 Secondary 写入的值为 "healthy"
					if string(resp.Kvs[0].Value) == "healthy" {
						isSecondaryHealthy = true
					}
				}

				if isSecondaryHealthy {
					log.Println("Secondary is HEALTHY. Initiating Failover...")
					
					// 5. 执行切换逻辑
					err := switchNginxTraffic(config.SecondaryIP)
					if err != nil {
						log.Printf("Critical: Failover failed: %v", err)
					} else {
						log.Println("Failover Success: Traffic switched to Secondary.")
						sendAlertEmail("Primary Down, Switched to Secondary")
					}
				} else {
					log.Println("Critical: Secondary is also UNHEALTHY or unreachable. No switch performed.")
					sendAlertEmail("CRITICAL: Primary Down and Secondary Unhealthy!")
				}
			} else if event.Type == clientv3.EventTypePut {
				// 可选：如果 Primary 恢复了 (PUT 事件)，是否自动切回？
				// 这里为了安全，通常建议手动切回，或者增加抖动检测逻辑。
				log.Println("Info: Primary heartbeat detected.")
			}
		}
	}
}

// switchNginxTraffic 修改配置并重载 Nginx
func switchNginxTraffic(targetIP string) error {
	// 1. 渲染配置文件
	tmpl, err := template.New("upstream").Parse(NginxUpstreamTpl)
	if err != nil {
		return err
	}

	f, err := os.Create(config.NginxConfPath)
	if err != nil {
		return err
	}
	defer f.Close()

	data := struct{ TargetIP string }{TargetIP: targetIP}
	if err := tmpl.Execute(f, data); err != nil {
		return err
	}

	// 2. 检查 Nginx 配置语法
	checkCmd := exec.Command("nginx", "-t")
	if output, err := checkCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("nginx config syntax error: %s, %v", string(output), err)
	}

	// 3. 重载 Nginx
	reloadCmd := exec.Command("nginx", "-s", "reload")
	if output, err := reloadCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("nginx reload failed: %s, %v", string(output), err)
	}

	log.Printf("Nginx reloaded, upstream pointing to %s", targetIP)
	return nil
}

// sendAlertEmail 发送邮件通知 (示例使用 SMTP)
func sendAlertEmail(message string) {
	// 请根据实际情况配置 SMTP 服务器
	from := "alert@your-company.com"
	password := "your-password"
	to := []string{config.UserEmail}
	smtpHost := "smtp.your-company.com"
	smtpPort := "587"

	msg := []byte("To: " + config.UserEmail + "\r\n" +
		"Subject: HA Controller Alert\r\n" +
		"\r\n" +
		message + "\r\n")

	auth := smtp.PlainAuth("", from, password, smtpHost)
	
	// 在演示代码中忽略错误处理，生产环境需完善
	err := smtp.SendMail(smtpHost+":"+smtpPort, auth, from, to, msg)
	if err != nil {
		log.Printf("Failed to send email: %v", err)
	} else {
		log.Println("Alert email sent.")
	}
}
