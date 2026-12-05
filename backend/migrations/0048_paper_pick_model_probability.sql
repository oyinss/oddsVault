-- Score the picked line with the model that was on screen, and keep the number
-- with the pick. Both sides are stored because the board shows both: a pick can
-- then be judged as a decision against a stated chance, not just as a result.
-- Nullable: an early snapshot with no projection has nothing to score.
ALTER TABLE paper_picks ADD COLUMN model_over numeric(5,4);
ALTER TABLE paper_picks ADD COLUMN model_under numeric(5,4);
