package hub

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"

	"github.com/nikpsov/keenloom/internal/ndms"
)

// PrefixTranslator выполняет 1:1 трансляцию сетевого префикса IPv4-пакета (userspace NETMAP)
// с инкрементальным пересчётом контрольных сумм IPv4, TCP и UDP (RFC 1624).
// Не зависит от наличия ядерного модуля xt_NETMAP.ko на прошивках KeeneticOS.
type PrefixTranslator struct {
	realNet    net.IPNet
	virtualNet net.IPNet
}

func NewPrefixTranslator(realCIDR, virtualCIDR string) (*PrefixTranslator, error) {
	_, rNet, err := net.ParseCIDR(strings.TrimSpace(realCIDR))
	if err != nil || rNet.IP.To4() == nil {
		return nil, fmt.Errorf("некорректный реальный CIDR: %s", realCIDR)
	}
	_, vNet, err := net.ParseCIDR(strings.TrimSpace(virtualCIDR))
	if err != nil || vNet.IP.To4() == nil {
		return nil, fmt.Errorf("некорректный виртуальный CIDR: %s", virtualCIDR)
	}
	rOnes, _ := rNet.Mask.Size()
	vOnes, _ := vNet.Mask.Size()
	if rOnes != vOnes {
		return nil, fmt.Errorf("маски реальной (/%d) и виртуальной (/%d) подсетей должны совпадать", rOnes, vOnes)
	}
	return &PrefixTranslator{
		realNet:    *rNet,
		virtualNet: *vNet,
	}, nil
}

// TranslateOutbound заменяет src IP из realNet на соответствующий IP из virtualNet (сохраняя хостовую часть).
func (t *PrefixTranslator) TranslateOutbound(pkt []byte) bool {
	return t.rewriteIPv4(pkt, true)
}

// TranslateInbound заменяет dst IP из virtualNet на соответствующий IP из realNet (сохраняя хостовую часть).
func (t *PrefixTranslator) TranslateInbound(pkt []byte) bool {
	return t.rewriteIPv4(pkt, false)
}

func (t *PrefixTranslator) rewriteIPv4(pkt []byte, outbound bool) bool {
	if len(pkt) < 20 || (pkt[0]>>4) != 4 {
		return false
	}
	ihl := int(pkt[0]&0x0f) * 4
	if ihl < 20 || len(pkt) < ihl {
		return false
	}

	var addrOffset int
	var fromNet, toNet *net.IPNet
	if outbound {
		addrOffset = 12 // Source IP
		fromNet = &t.realNet
		toNet = &t.virtualNet
	} else {
		addrOffset = 16 // Destination IP
		fromNet = &t.virtualNet
		toNet = &t.realNet
	}

	origIP := net.IPv4(pkt[addrOffset], pkt[addrOffset+1], pkt[addrOffset+2], pkt[addrOffset+3])
	if !fromNet.Contains(origIP) {
		return false
	}

	toBase := toNet.IP.To4()
	mask := toNet.Mask
	var newIP [4]byte
	for i := 0; i < 4; i++ {
		newIP[i] = (toBase[i] & mask[i]) | (origIP[i+12] & ^mask[i])
	}

	oldHi := binary.BigEndian.Uint16(pkt[addrOffset : addrOffset+2])
	oldLo := binary.BigEndian.Uint16(pkt[addrOffset+2 : addrOffset+4])
	newHi := binary.BigEndian.Uint16(newIP[0:2])
	newLo := binary.BigEndian.Uint16(newIP[2:4])

	copy(pkt[addrOffset:addrOffset+4], newIP[:])

	// Инкрементально обновляем IPv4 header checksum (offset 10).
	ipCsum := binary.BigEndian.Uint16(pkt[10:12])
	ipCsum = csumUpdate16(ipCsum, oldHi, newHi)
	ipCsum = csumUpdate16(ipCsum, oldLo, newLo)
	binary.BigEndian.PutUint16(pkt[10:12], ipCsum)

	// Инкрементально обновляем L4 checksum (TCP=6, UDP=17) с учётом псевдозаголовка.
	proto := pkt[9]
	if proto == 6 && len(pkt) >= ihl+18 {
		tcpCsum := binary.BigEndian.Uint16(pkt[ihl+16 : ihl+18])
		tcpCsum = csumUpdate16(tcpCsum, oldHi, newHi)
		tcpCsum = csumUpdate16(tcpCsum, oldLo, newLo)
		binary.BigEndian.PutUint16(pkt[ihl+16:ihl+18], tcpCsum)
	} else if proto == 17 && len(pkt) >= ihl+8 {
		udpCsum := binary.BigEndian.Uint16(pkt[ihl+6 : ihl+8])
		if udpCsum != 0 {
			udpCsum = csumUpdate16(udpCsum, oldHi, newHi)
			udpCsum = csumUpdate16(udpCsum, oldLo, newLo)
			if udpCsum == 0 {
				udpCsum = 0xffff
			}
			binary.BigEndian.PutUint16(pkt[ihl+6:ihl+8], udpCsum)
		}
	}
	return true
}

// csumUpdate16 реализует RFC 1624 incremental checksum update для одного 16-битного слова.
func csumUpdate16(oldCsum, oldVal, newVal uint16) uint16 {
	sum := uint32(^oldCsum) + uint32(^oldVal) + uint32(newVal)
	for (sum >> 16) != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

// DeriveHubVirtualSubnet вычисляет виртуальную 1:1 /24 подсеть для самого Хаба
// (например, для "10.100.0.1/24" -> "10.100.1.0/24"), чтобы узлы с совпадающей LAN (192.168.1.0/24)
// могли обращаться к устройствам Хаба по адресам 10.100.1.X.
func DeriveHubVirtualSubnet(hubSubnet string) string {
	raw := strings.TrimSpace(hubSubnet)
	if idx := strings.IndexByte(raw, '/'); idx >= 0 {
		raw = raw[:idx]
	}
	if ip := net.ParseIP(raw).To4(); ip != nil {
		return fmt.Sprintf("%d.%d.1.0/24", ip[0], ip[1])
	}
	return "10.100.1.0/24"
}

// DeriveNodeVirtualSubnet вычисляет детерминированную виртуальную /24 подсеть для узла
// по его служебному IP в Хабе: например, для "10.100.0.2/32" -> "10.100.2.0/24".
// Гарантирует отсутствие конфликтов между узлами и простое запоминание (10.100.0.N <-> 10.100.N.X).
func DeriveNodeVirtualSubnet(nodeTunIP string, usedCIDRs []string) string {
	raw := strings.TrimSpace(nodeTunIP)
	if idx := strings.IndexByte(raw, '/'); idx >= 0 {
		raw = raw[:idx]
	}
	if ip := net.ParseIP(raw).To4(); ip != nil && ip[3] >= 2 && ip[3] <= 254 {
		cand := fmt.Sprintf("%d.%d.%d.0/24", ip[0], ip[1], ip[3])
		conflict := false
		for _, u := range usedCIDRs {
			if ndms.CIDRsOverlap(cand, u) {
				conflict = true
				break
			}
		}
		if !conflict {
			return cand
		}
	}
	return SuggestVirtualSubnet(usedCIDRs)
}

// SuggestVirtualSubnet подбирает свободную виртуальную /24 подсеть из диапазона 10.100.2..254.0/24.
func SuggestVirtualSubnet(usedCIDRs []string) string {
	for third := 2; third <= 254; third++ {
		cand := fmt.Sprintf("10.100.%d.0/24", third)
		conflict := false
		for _, u := range usedCIDRs {
			if ndms.CIDRsOverlap(cand, u) {
				conflict = true
				break
			}
		}
		if !conflict {
			return cand
		}
	}
	return "10.200.2.0/24"
}
