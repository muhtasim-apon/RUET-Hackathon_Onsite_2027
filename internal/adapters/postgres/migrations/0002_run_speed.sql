-- The city sends the speed as a decimal number, such as 9.0.
ALTER TABLE runs ALTER COLUMN seconds_per_minute TYPE double precision;
