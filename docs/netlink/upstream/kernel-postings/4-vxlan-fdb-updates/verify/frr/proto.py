import sys
tag,p=sys.argv[1:]
t=open(p).read()
old='''			NL_SET_ERR_MSG(extack, "Invalid src vni");
			return -EINVAL;
		}
'''
assert t.count(old)==1
if tag=="rejdiff":
    new=old+'''		if (!(cfg->flags & VXLAN_F_COLLECT_METADATA) &&
		    cpu_to_be32(nla_get_u32(tb[NDA_SRC_VNI])) != cfg->vni) {
			NL_SET_ERR_MSG(extack, "src vni differs from the device vni");
			return -EINVAL;
		}
'''
else:
    new=old+'''		if (!(cfg->flags & VXLAN_F_COLLECT_METADATA)) {
			NL_SET_ERR_MSG(extack, "src vni needs external mode");
			return -EINVAL;
		}
'''
open(p,"w").write(t.replace(old,new))
