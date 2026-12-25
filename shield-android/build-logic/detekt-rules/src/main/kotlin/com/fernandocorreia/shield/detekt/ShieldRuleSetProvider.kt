package com.fernandocorreia.shield.detekt

import dev.detekt.api.RuleName
import dev.detekt.api.RuleSet
import dev.detekt.api.RuleSetId
import dev.detekt.api.RuleSetProvider

class ShieldRuleSetProvider : RuleSetProvider {
    override val ruleSetId: RuleSetId = RuleSetId("shield")

    override fun instance(): RuleSet =
        RuleSet(
            ruleSetId,
            mapOf(
                RuleName("NoHardcodedUiText") to ::NoHardcodedUiText,
                RuleName("NoNotNullAssertion") to ::NoNotNullAssertion,
                RuleName("UseAppClock") to ::UseAppClock,
            ),
        )
}
