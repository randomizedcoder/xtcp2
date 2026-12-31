// SPDX-License-Identifier: GPL-2.0-only
/* Test-only workload: one deterministic crash shape per case, the
 * crasher-collection loop's rows (the kcsan-task-flags repro is the
 * shape). The loop (nix/kernel/nfs-fuzz.nix, N4-T02) boots the guest
 * once per case with nfs-fuzz.case=<name> on the command line and
 * checks that each run is classified and recorded the way its table
 * row expects:
 *
 *   uaf    a use-after-free read: one KASAN report, guest survives
 *   oob    a write one byte past a 32-byte allocation
 *   oops   a NULL pointer read: the oops kills the insmod task, the
 *          guest keeps running (PANIC_ON_OOPS is off)
 *   panic  panic(): the guest dies; the loop must record it and boot
 *          the next run
 *   hang   the module's init never returns: the loop's per-run budget
 *          must cut it off
 *   clean  no splat at all: the control row
 *
 * Every case that returns prints NFS_FUZZ_REPRO_PASS after its marker,
 * so a report on the serial console is proven collected rather than
 * fatal to the guest.
 */
#include <linux/delay.h>
#include <linux/init.h>
#include <linux/module.h>
#include <linux/panic.h>
#include <linux/printk.h>
#include <linux/slab.h>
#include <linux/string.h>

struct nfs_fuzz_probe {
	unsigned int valid;
	unsigned long cookie[3];
};

static char *nfs_fuzz_case;
module_param_named(case, nfs_fuzz_case, charp, 0600);
MODULE_PARM_DESC(case, "crash shape: uaf, oob, oops, panic, hang or clean");

static int __init nfs_fuzz_repro_init(void)
{
	struct nfs_fuzz_probe *probe;
	const char *shape = nfs_fuzz_case ? nfs_fuzz_case : "uaf";
	unsigned int valid = 0;

	pr_info("NFS_FUZZ_REPRO_START case=%s\n", shape);

	if (sysfs_streq(shape, "clean"))
		goto pass;

	if (sysfs_streq(shape, "oob")) {
		u8 *buf = kmalloc(32, GFP_KERNEL);

		if (!buf)
			return -ENOMEM;
		/* The first byte of the redzone: slab-out-of-bounds write.
		 * The report is non-fatal, so the store itself lands. */
		buf[32] = 1;
		kfree(buf);
		goto pass;
	}

	if (sysfs_streq(shape, "oops")) {
		volatile unsigned int *nil = NULL;

		/* Under KASAN a NULL read may be reported before it
		 * faults; either way the page fault oopses this task. */
		valid = *nil;
		pr_info("NFS_FUZZ_REPRO_OOPS survived valid=%x\n", valid);
		goto pass;
	}

	if (sysfs_streq(shape, "panic"))
		panic("NFS_FUZZ_REPRO_PANIC\n");

	if (sysfs_streq(shape, "hang")) {
		/* The insmod syscall never returns; the host ends it. */
		for (;;)
			msleep(1000);
	}

	if (!sysfs_streq(shape, "uaf")) {
		pr_err("NFS_FUZZ_REPRO_UNKNOWN case=%s\n", shape);
		return -EINVAL;
	}

	probe = kmalloc(sizeof(*probe), GFP_KERNEL);
	if (!probe)
		return -ENOMEM;
	probe->valid = 0x5eed0f4d;
	kfree(probe);
	/* Deliberate read of the freed object: the KASAN report names
	 * this function (the boot check's sentinel). */
	valid = probe->valid;

pass:
	pr_info("NFS_FUZZ_REPRO_DONE valid=%x\n", valid);
	pr_info("NFS_FUZZ_REPRO_PASS\n");
	return 0;
}

static void __exit nfs_fuzz_repro_exit(void)
{
}

module_init(nfs_fuzz_repro_init);
module_exit(nfs_fuzz_repro_exit);
MODULE_LICENSE("GPL");
MODULE_DESCRIPTION("Test-only KASAN crash-shape reproducer");
