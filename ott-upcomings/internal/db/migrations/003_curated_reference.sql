ALTER TABLE release_sources ADD COLUMN reference_url TEXT
    CHECK (reference_url IS NULL OR source = 'ours');
