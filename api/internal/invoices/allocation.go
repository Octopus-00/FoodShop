package invoices

import (
	"errors"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

type allocatedLine struct{ HT, VAT, TTC string }

type remainder struct {
	index int
	value *big.Int
	id    int64
}

func allocate(source Source) ([]allocatedLine, error) {
	if len(source.Items) == 0 {
		return nil, ErrInvalidSource
	}
	htTarget, ok := new(big.Int).SetString(source.TotalHTCents, 10)
	if !ok || htTarget.Sign() < 0 {
		return nil, ErrInvalidSource
	}
	result := make([]allocatedLine, len(source.Items))
	htFloors := make([]*big.Int, len(source.Items))
	htRemainders := make([]remainder, len(source.Items))
	for index, item := range source.Items {
		milli, err := parseScaled(item.LineHTExactCents, 3)
		id, idErr := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || idErr != nil || id <= 0 {
			return nil, ErrInvalidSource
		}
		htFloors[index], htRemainders[index].value = new(big.Int).QuoRem(milli, big.NewInt(1000), new(big.Int))
		htRemainders[index].index, htRemainders[index].id = index, id
	}
	if err := distribute(htFloors, htRemainders, htTarget); err != nil {
		return nil, err
	}

	vatByRate := make(map[string]*big.Int, len(source.VAT))
	for _, group := range source.VAT {
		value, ok := new(big.Int).SetString(group.VATCents, 10)
		if !ok || value.Sign() < 0 {
			return nil, ErrInvalidSource
		}
		vatByRate[group.Rate] = value
	}
	vatValues := make([]*big.Int, len(source.Items))
	for rate, target := range vatByRate {
		rateValue, err := parseScaled(rate, 2)
		if err != nil {
			return nil, ErrInvalidSource
		}
		var indexes []int
		var floors []*big.Int
		var remainders []remainder
		for index, item := range source.Items {
			if item.VATRate != rate {
				continue
			}
			milli, err := parseScaled(item.LineHTExactCents, 3)
			id, idErr := strconv.ParseInt(item.ID, 10, 64)
			if err != nil || idErr != nil {
				return nil, ErrInvalidSource
			}
			numerator := new(big.Int).Mul(milli, rateValue)
			floor, remaining := new(big.Int).QuoRem(numerator, big.NewInt(10_000_000), new(big.Int))
			indexes = append(indexes, index)
			floors = append(floors, floor)
			remainders = append(remainders, remainder{index: len(floors) - 1, value: remaining, id: id})
		}
		if len(indexes) == 0 || distribute(floors, remainders, target) != nil {
			return nil, ErrInvalidSource
		}
		for index, sourceIndex := range indexes {
			vatValues[sourceIndex] = floors[index]
		}
	}
	for index := range result {
		if vatValues[index] == nil {
			return nil, ErrInvalidSource
		}
		result[index].HT = htFloors[index].String()
		result[index].VAT = vatValues[index].String()
		result[index].TTC = new(big.Int).Add(htFloors[index], vatValues[index]).String()
	}
	return result, nil
}

func distribute(values []*big.Int, remainders []remainder, target *big.Int) error {
	sum := new(big.Int)
	for _, value := range values {
		sum.Add(sum, value)
	}
	delta := new(big.Int).Sub(target, sum)
	if !delta.IsInt64() || delta.Sign() < 0 || delta.Int64() > int64(len(values)) {
		return errors.New("invalid cent allocation")
	}
	sort.Slice(remainders, func(i, j int) bool {
		comparison := remainders[i].value.Cmp(remainders[j].value)
		if comparison == 0 {
			return remainders[i].id < remainders[j].id
		}
		return comparison > 0
	})
	for index := int64(0); index < delta.Int64(); index++ {
		values[remainders[index].index].Add(values[remainders[index].index], big.NewInt(1))
	}
	return nil
}

func parseScaled(value string, scale int) (*big.Int, error) {
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return nil, ErrInvalidSource
	}
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) > scale {
		return nil, ErrInvalidSource
	}
	fraction += strings.Repeat("0", scale-len(fraction))
	result, ok := new(big.Int).SetString(parts[0]+fraction, 10)
	if !ok || result.Sign() < 0 {
		return nil, ErrInvalidSource
	}
	return result, nil
}
