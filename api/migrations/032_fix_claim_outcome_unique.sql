
ALTER TABLE claim_outcomes
ADD CONSTRAINT uq_claim_outcome_claim
UNIQUE (claim_id);

