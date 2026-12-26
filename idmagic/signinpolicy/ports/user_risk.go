package ports

import (
	"context"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// UserRisks は利用者のリスクの現在の水準を返す。Authentication が満たし、組み立て地点が結ぶ。
type UserRisks interface {
	UserRiskLevel(ctx context.Context, tenantID, userID string) (policydomain.SignInRiskLevel, error)
}

// UserRiskForRules は、規則の評価に渡す利用者のリスクを読む。利用者のリスクを条件にした有効な規則が
// なければ読まない。risks が nil の構成では未評価を返し、評価器が安全な側に倒す。
func UserRiskForRules(
	ctx context.Context, risks UserRisks, rules []policydomain.SignInRule, tenantID, userID string,
) (policydomain.UserRisk, error) {
	if risks == nil || !policydomain.ReadsUserRisk(rules) {
		return policydomain.UserRisk{}, nil
	}
	level, err := risks.UserRiskLevel(ctx, tenantID, userID)
	if err != nil {
		return policydomain.UserRisk{}, err
	}
	return policydomain.UserRisk{Level: level, Evaluated: true}, nil
}
