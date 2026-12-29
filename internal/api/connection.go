// Halaman koneksi cluster: info endpoint dan perintah siap pakai.
package api

import (
	"fmt"
	"sort"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// connEndpoint adalah satu node tujuan koneksi.
type connEndpoint struct {
	Name    string
	Role    string
	RoleKey string
	Host    string
	Port    int
	Status  string
	Primary bool
}

// connInfo mengumpulkan informasi koneksi untuk sebuah cluster.
type connInfo struct {
	ClusterName string
	ClusterType string
	Primary     connEndpoint
	Endpoints   []connEndpoint
	ReplUser    string
	BasePort    int
}

// buildConnInfo menyusun info koneksi dari cluster. Node primary diutamakan
// sebagai tujuan koneksi default.
func buildConnInfo(c *model.Cluster) connInfo {
	info := connInfo{
		ClusterName: c.Name,
		ClusterType: model.TypeLabel("en", c.Type),
		ReplUser:    c.Config.ReplUser,
		BasePort:    c.Config.BasePort,
	}
	for _, n := range c.Nodes {
		if n == nil {
			continue
		}
		ep := connEndpoint{
			Name:    n.Name,
			Role:    model.StatusLabel("en", n.Role),
			Host:    n.Host,
			Port:    n.Port,
			Status:  n.Status,
			Primary: n.Role == model.RolePrimary,
		}
		if ep.Host == "" {
			ep.Host = n.Name
		}
		if ep.Port == 0 {
			ep.Port = 3306
		}
		info.Endpoints = append(info.Endpoints, ep)
		if ep.Primary && info.Primary.Host == "" {
			info.Primary = ep
		}
	}
	if info.Primary.Host == "" && len(info.Endpoints) > 0 {
		info.Primary = info.Endpoints[0]
	}
	sort.SliceStable(info.Endpoints, func(i, j int) bool {
		if info.Endpoints[i].Primary != info.Endpoints[j].Primary {
			return info.Endpoints[i].Primary
		}
		return info.Endpoints[i].Name < info.Endpoints[j].Name
	})
	return info
}

// connCommands mengembalikan daftar perintah siap pakai untuk menyalin.
func connCommands(info connInfo) []struct{ Label, Command string } {
	host := info.Primary.Host
	if host == "" {
		return nil
	}
	port := info.Primary.Port
	user := info.ReplUser
	if user == "" {
		user = "repl"
	}
	var out []struct{ Label, Command string }
	out = append(out, struct{ Label, Command string }{
		"mysql CLI",
		fmt.Sprintf("mysql -h %s -P %d -u root -p", host, port),
	})
	out = append(out, struct{ Label, Command string }{
		"DSN",
		fmt.Sprintf("mysql://root@%s:%d/", host, port),
	})
	out = append(out, struct{ Label, Command string }{
		"Replication user",
		fmt.Sprintf("mysql -h %s -P %d -u %s -p", host, port, user),
	})
	out = append(out, struct{ Label, Command string }{
		"Health check",
		fmt.Sprintf("mysqladmin -h %s -P %d -u root -p ping", host, port),
	})
	return out
}

// joinHostPort menyatukan host & port untuk tampilan.
func joinHostPort(host string, port int) string {
	if port == 0 {
		port = 3306
	}
	if strings.Contains(host, ":") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}
