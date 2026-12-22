// SPDX-License-Identifier: GPL-2.0-only
/* Test-only workload: a deliberate use-after-free read, the crasher
 * collection loop's first row (the kcsan-task-flags repro is the shape).
 * The read is deterministic, so exactly one KASAN report lands on the
 * serial console, and the marker after it proves the report was
 * collected rather than the guest dying on it.
 */
#include <linux/init.h>
#include <linux/module.h>
#include <linux/printk.h>
#include <linux/slab.h>

struct nfs_fuzz_probe {
	unsigned int valid;
	unsigned long cookie[3];
};

static int __init nfs_fuzz_repro_init(void)
{
	struct nfs_fuzz_probe *probe;
	unsigned int valid;

	pr_info("NFS_FUZZ_REPRO_START\n");
	probe = kmalloc(sizeof(*probe), GFP_KERNEL);
	if (!probe)
		return -ENOMEM;
	probe->valid = 0x5eed0f4d;
	kfree(probe);
	valid = probe->valid;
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
MODULE_DESCRIPTION("Test-only KASAN use-after-free reproducer");
