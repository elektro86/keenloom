package ndms

import (
	"context"
	"errors"
	"strings"
)

// Префиксы описаний интерфейсов NDMS, создаваемых keenloom. Описание — «имя подключения» в UI Keenetic,
// а заодно маркер владения: изменять и удалять можно только интерфейсы с нашим префиксом.
const (
	DescTunClient = "kl-tc"   // клиент VK TURN (OpkgTun)
	DescTunServer = "kl-ts"   // сервер VK TURN (OpkgTun)
	DescHub       = "kl-hub"  // WireGuard Хаба
	DescNode      = "kl-node" // WireGuard Узла

	descSep = " // "

	// Устаревшие префиксы (до 0.2.5) — распознаются навсегда: у остановленных инстансов
	// описание обновится только при следующем запуске.
	legacyDescTun = "kl"
)

var ownedDescPrefixes = []string{
	DescTunClient + descSep,
	DescTunServer + descSep,
	DescHub + descSep, // также legacy «kl-hub // » у Узла
	DescNode + descSep,
	legacyDescTun + descSep,
}

// ErrForeignInterface — интерфейс с таким именем уже существует, но принадлежит не keenloom.
var ErrForeignInterface = errors.New("интерфейс занят сторонним пакетом (описание без префикса keenloom)")

// Desc формирует описание интерфейса: «<prefix> // <name>».
func Desc(prefix, name string) string {
	return prefix + descSep + name
}

// IsOwnedDescription сообщает, что описание интерфейса создано keenloom (новый или устаревший префикс).
func IsOwnedDescription(desc string) bool {
	for _, p := range ownedDescPrefixes {
		if strings.HasPrefix(desc, p) {
			return true
		}
	}
	return false
}

// ifaceOwnership возвращает признаки существования интерфейса и принадлежности его keenloom.
func (m *OpkgTunManager) ifaceOwnership(ctx context.Context, name string) (exists, owned bool, err error) {
	ifaces, err := m.ListInterfaces(ctx)
	if err != nil {
		return false, false, err
	}
	item, ok := ifaces[name]
	if !ok {
		return false, false, nil
	}
	desc, _ := item["description"].(string)
	return true, IsOwnedDescription(desc), nil
}

// IsForeignInterface возвращает true, если интерфейс существует и не принадлежит keenloom.
func (m *OpkgTunManager) IsForeignInterface(ctx context.Context, name string) (bool, error) {
	exists, owned, err := m.ifaceOwnership(ctx, strings.TrimSpace(name))
	if err != nil {
		return false, err
	}
	return exists && !owned, nil
}

// mutableOwned: true — интерфейс наш, можно менять/удалять. Отсутствующий или чужой интерфейс не трогаем.
func (m *OpkgTunManager) mutableOwned(ctx context.Context, name string) (bool, error) {
	exists, owned, err := m.ifaceOwnership(ctx, name)
	if err != nil {
		return false, err
	}
	return exists && owned, nil
}
