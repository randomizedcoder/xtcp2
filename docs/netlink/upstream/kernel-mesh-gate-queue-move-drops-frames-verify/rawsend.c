// rawsend IFACE DST_MAC COUNT [SPREAD USLEEP]: send COUNT test frames to
// DST_MAC from IFACE. With SPREAD, loop for ever over SPREAD destinations
// (the last two address bytes vary), sleeping USLEEP between destinations.
#include <arpa/inet.h>
#include <linux/if_packet.h>
#include <net/ethernet.h>
#include <net/if.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/socket.h>
#include <unistd.h>

int main(int argc, char **argv)
{
	unsigned char frame[14 + 64] = { 0 };
	struct sockaddr_ll ll = { .sll_family = AF_PACKET, .sll_halen = 6 };
	struct ifreq ifr = { 0 };
	unsigned int m[6];
	int fd, i, n, spread = 0, pause = 0, d = 0;

	if ((argc != 4 && argc != 6) || sscanf(argv[2], "%x:%x:%x:%x:%x:%x", &m[0], &m[1],
				&m[2], &m[3], &m[4], &m[5]) != 6) {
		fprintf(stderr, "usage: rawsend IFACE DST_MAC COUNT\n");
		return 2;
	}
	n = atoi(argv[3]);
	if (argc == 6) {
		spread = atoi(argv[4]);
		pause = atoi(argv[5]);
	}
	fd = socket(AF_PACKET, SOCK_RAW, htons(0x88b5));
	if (fd < 0) {
		perror("socket");
		return 1;
	}
	if (spread) {
		int big = 64 << 20;

		// Queued frames stay charged to the socket; do not block on them.
		setsockopt(fd, SOL_SOCKET, SO_SNDBUFFORCE, &big, sizeof(big));
	}
	snprintf(ifr.ifr_name, sizeof(ifr.ifr_name), "%s", argv[1]);
	if (ioctl(fd, SIOCGIFHWADDR, &ifr) < 0) {
		perror("SIOCGIFHWADDR");
		return 1;
	}
	memcpy(frame + 6, ifr.ifr_hwaddr.sa_data, 6);
	if (ioctl(fd, SIOCGIFINDEX, &ifr) < 0) {
		perror("SIOCGIFINDEX");
		return 1;
	}
	ll.sll_ifindex = ifr.ifr_ifindex;
	for (i = 0; i < 6; i++)
		frame[i] = ll.sll_addr[i] = (unsigned char)m[i];
	frame[12] = 0x88;
	frame[13] = 0xb5;
again:
	for (i = 0; i < n; i++) {
		frame[14] = (unsigned char)i;
		if (sendto(fd, frame, sizeof(frame), 0, (struct sockaddr *)&ll,
			   sizeof(ll)) < 0 && !spread) {
			perror("sendto");
			return 1;
		}
	}
	if (spread) {
		d = (d + 1) % spread;
		frame[4] = (unsigned char)(m[4] + d / 256);
		frame[5] = (unsigned char)(m[5] + d % 256);
		if (pause)
			usleep(pause);
		goto again;
	}
	close(fd);
	return 0;
}
