// SPDX-License-Identifier: GPL-2.0-only
/* Test-only workload: capability checks in a worker observed by timer ticks. */
#include <linux/capability.h>
#include <linux/init.h>
#include <linux/jiffies.h>
#include <linux/module.h>
#include <linux/sched.h>
#include <linux/user_namespace.h>
#include <linux/workqueue.h>

static unsigned int checks;
static unsigned int failures;

static void check_capabilities(struct work_struct *work)
{
	unsigned long end = jiffies + 10 * HZ;
	unsigned int i;

	for (i = 0; i < 1000000 && time_before(jiffies, end); i++) {
		if (!ns_capable(&init_user_ns, CAP_DAC_OVERRIDE))
			failures++;
		checks++;
		if (!(i & 255))
			cond_resched();
	}
}

static DECLARE_WORK(capability_work, check_capabilities);

static int __init task_flags_repro_init(void)
{
	pr_info("KCSAN_FLAGS_REPRO_START\n");
	schedule_work(&capability_work);
	flush_work(&capability_work);
	pr_info("KCSAN_FLAGS_REPRO_DONE checks=%u failures=%u\n",
		checks, failures);
	return failures || !checks ? -EINVAL : 0;
}

static void __exit task_flags_repro_exit(void)
{
}

module_init(task_flags_repro_init);
module_exit(task_flags_repro_exit);
MODULE_LICENSE("GPL");
MODULE_DESCRIPTION("Test-only KCSAN task-flags capability/timer workload");
