-- Chegara qiymatlarini ikki kishi o'zgartiradi: biri taklif qiladi, boshqasi qaror qiladi.

ALTER TABLE cfg.goalpost ADD COLUMN decision_note text;

-- Bitta indikator uchun bir vaqtda bitta ochiq taklif bo'ladi.
CREATE UNIQUE INDEX goalpost_one_proposed_idx
    ON cfg.goalpost (methodology, indicator) WHERE status = 'proposed';

ALTER TABLE cfg.goalpost
    ADD FOREIGN KEY (proposed_by) REFERENCES iam.app_user,
    ADD FOREIGN KEY (decided_by) REFERENCES iam.app_user;
