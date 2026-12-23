// 通过 HNetCfg.FwPolicy2 COM 接口管理 Windows 防火墙入站规则
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	// firewallPolicyProgID 是防火墙策略 COM 对象的 ProgID。
	firewallPolicyProgID = "HNetCfg.FwPolicy2"
	// firewallRuleProgID 是防火墙规则 COM 对象的 ProgID。
	firewallRuleProgID = "HNetCfg.FWRule"
	// firewallDirectionIn 对应 NET_FW_RULE_DIR_IN。
	firewallDirectionIn int32 = 1
	// firewallActionAllow 对应 NET_FW_ACTION_ALLOW。
	firewallActionAllow int32 = 1
	// firewallProfilesAll 对应 NET_FW_PROFILE2_ALL，覆盖域、专用与公用配置文件。
	firewallProfilesAll int32 = 0x7FFFFFFF
	// firewallProtocolAny 对应 NET_FW_IP_PROTOCOL_ANY。
	firewallProtocolAny int32 = 256
	// firewallMaxDeleteRounds 限制同名规则的重复删除次数，防止规则无法删除时死循环。
	firewallMaxDeleteRounds = 32
)

// firewallController 通过 COM 管理防火墙规则，不解析 netsh 的本地化输出。
type firewallController struct{}

// newFirewallController 创建 Windows 防火墙控制器。
func newFirewallController() *firewallController {
	return &firewallController{}
}

// Add 添加按程序放行的入站规则，同名规则先删除再添加。
func (firewallController) Add(rule FirewallRule) error {
	if strings.TrimSpace(rule.Name) == "" {
		return errors.New("防火墙规则名不能为空")
	}

	return withFirewallRules(func(rules *ole.IDispatch) error {
		if err := removeRulesByName(rules, rule.Name); err != nil {
			return err
		}

		return addRule(rules, rule)
	})
}

// ListNames 枚举全部规则，返回名称以 prefix 开头的规则名，前缀比较不区分大小写。
func (firewallController) ListNames(prefix string) ([]string, error) {
	names := []string{}

	err := withFirewallRules(func(rules *ole.IDispatch) error {
		allNames, err := listRuleNames(rules)
		if err != nil {
			return err
		}

		lowerPrefix := strings.ToLower(prefix)

		for _, name := range allNames {
			if strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
				names = append(names, name)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return names, nil
}

// Delete 删除指定名称的规则，规则不存在时返回 nil。
func (firewallController) Delete(name string) error {
	return withFirewallRules(func(rules *ole.IDispatch) error {
		return removeRulesByName(rules, name)
	})
}

// withFirewallRules 在 COM 套间内取得防火墙规则集合并执行操作。
func withFirewallRules(action func(rules *ole.IDispatch) error) error {
	return withCOM(func() error {
		policyUnknown, err := oleutil.CreateObject(firewallPolicyProgID)
		if err != nil {
			return fmt.Errorf("创建防火墙策略对象失败: %w", mapAccessDenied(err))
		}
		defer policyUnknown.Release()

		policy, err := policyUnknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return fmt.Errorf("获取防火墙策略接口失败: %w", err)
		}
		defer policy.Release()

		rulesVariant, err := oleutil.GetProperty(policy, "Rules")
		if err != nil {
			return fmt.Errorf("读取防火墙规则集合失败: %w", mapAccessDenied(err))
		}
		defer rulesVariant.Clear()

		return action(rulesVariant.ToIDispatch())
	})
}

// addRule 创建规则对象并写入入站、允许、全部配置文件与全部协议的属性后加入集合。
func addRule(rules *ole.IDispatch, rule FirewallRule) error {
	ruleUnknown, err := oleutil.CreateObject(firewallRuleProgID)
	if err != nil {
		return fmt.Errorf("创建防火墙规则对象失败: %w", err)
	}
	defer ruleUnknown.Release()

	ruleDispatch, err := ruleUnknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return fmt.Errorf("获取防火墙规则接口失败: %w", err)
	}
	defer ruleDispatch.Release()

	properties := []struct {
		name  string
		value interface{}
	}{
		{"Name", rule.Name},
		{"Description", rule.Description},
		{"ApplicationName", rule.ProgramPath},
		{"Protocol", firewallProtocolAny},
		{"Direction", firewallDirectionIn},
		{"Action", firewallActionAllow},
		{"Profiles", firewallProfilesAll},
		{"Enabled", true},
	}

	for _, property := range properties {
		if _, err := oleutil.PutProperty(ruleDispatch, property.name, property.value); err != nil {
			return fmt.Errorf("设置防火墙规则属性 %s 失败: %w", property.name, err)
		}
	}

	if _, err := oleutil.CallMethod(rules, "Add", ruleDispatch); err != nil {
		return fmt.Errorf("添加防火墙规则 %s 失败: %w", rule.Name, mapAccessDenied(err))
	}

	return nil
}

// removeRulesByName 反复删除同名规则直到枚举结果里不再有它，规则不存在时直接返回。
func removeRulesByName(rules *ole.IDispatch, name string) error {
	for round := 0; round < firewallMaxDeleteRounds; round++ {
		hasRule, err := hasRuleName(rules, name)
		if err != nil {
			return err
		}

		if !hasRule {
			return nil
		}

		if _, err := oleutil.CallMethod(rules, "Remove", name); err != nil {
			return fmt.Errorf("删除防火墙规则 %s 失败: %w", name, mapAccessDenied(err))
		}
	}

	return fmt.Errorf("删除防火墙规则 %s 失败: 重复删除 %d 次后仍然存在", name, firewallMaxDeleteRounds)
}

// hasRuleName 判断集合中是否存在名称完全相同（不区分大小写）的规则。
func hasRuleName(rules *ole.IDispatch, name string) (bool, error) {
	names, err := listRuleNames(rules)
	if err != nil {
		return false, err
	}

	for _, existingName := range names {
		if strings.EqualFold(existingName, name) {
			return true, nil
		}
	}

	return false, nil
}

// listRuleNames 枚举规则集合，返回全部规则名。
func listRuleNames(rules *ole.IDispatch) ([]string, error) {
	names := []string{}

	err := oleutil.ForEach(rules, func(item *ole.VARIANT) error {
		defer item.Clear()

		ruleDispatch := item.ToIDispatch()
		if ruleDispatch == nil {
			return nil
		}

		nameVariant, err := oleutil.GetProperty(ruleDispatch, "Name")
		if err != nil {
			return fmt.Errorf("读取防火墙规则名失败: %w", err)
		}
		defer nameVariant.Clear()

		names = append(names, nameVariant.ToString())

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("枚举防火墙规则失败: %w", err)
	}

	return names, nil
}
