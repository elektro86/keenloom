package api

import (
	"context"
	"net"
	"net/http"
	"runtime"
	"sort"
	"time"
)

type updateConnectionOption struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
}

func (h *SystemHandlers) ListUpdateConnections(w http.ResponseWriter, r *http.Request) {
	options := make([]updateConnectionOption, 0)
	if runtime.GOOS != "linux" {
		writeJSON(w, http.StatusOK, options)
		return
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "не удалось получить сетевые интерфейсы", "INTERFACES_UNAVAILABLE")
		return
	}
	sort.Slice(ifaces, func(i, j int) bool { return ifaces[i].Name < ifaces[j].Name })
	up := make(map[string]bool, len(ifaces))
	for _, iface := range ifaces {
		up[iface.Name] = iface.Flags&net.FlagUp != 0
	}

	managed := make(map[string]bool)
	if h.exits != nil {
		exits := h.exits.List()
		sort.SliceStable(exits, func(i, j int) bool { return exits[i].Name < exits[j].Name })
		for _, exit := range exits {
			managed[exit.KernelIface] = true
			options = append(options, updateConnectionOption{
				ID: "exit:" + exit.InstanceID, Label: "Keenloom · " + exit.Name,
				Available: exit.State == "up" && up[exit.KernelIface],
			})
		}
	}

	var labels map[string]string
	if h.opkgTun != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		labels = h.opkgTun.UpdateConnectionLabels(ctx)
	}
	for _, iface := range ifaces {
		if managed[iface.Name] || !isUpdateConnection(iface, labels[iface.Name]) {
			continue
		}
		label := iface.Name
		if name := labels[iface.Name]; name != "" && name != iface.Name {
			label = name + " (" + iface.Name + ")"
		}
		options = append(options, updateConnectionOption{
			ID: "iface:" + iface.Name, Label: label, Available: true,
		})
	}
	writeJSON(w, http.StatusOK, options)
}

// Third-party TUN and WireGuard devices can exist outside NDMS.
func isUpdateConnection(iface net.Interface, label string) bool {
	return iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagLoopback == 0 &&
		(label != "" || iface.Flags&net.FlagPointToPoint != 0)
}
