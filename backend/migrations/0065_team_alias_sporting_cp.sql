-- ESPN and FotMob publish the Lisbon club as "Sporting CP"; the canonical
-- team created from the bookmaker feed is "Sporting Clube de Portugal". The
-- abbreviation is not a partial spelling the identity check can resolve, so
-- it is recorded as an explicit provider alias, the same way migration 0054
-- recorded FotMob's shortened Erzurumspor spelling.

INSERT INTO team_aliases (team_id, provider, alias, alias_key, reason)
SELECT id, 'espn', 'Sporting CP', 'sporting cp',
       'ESPN abbreviates Sporting Clube de Portugal to Sporting CP'
FROM teams
WHERE name = 'Sporting Clube de Portugal'
ON CONFLICT (alias_key, provider) DO UPDATE SET reason = EXCLUDED.reason;

INSERT INTO team_aliases (team_id, provider, alias, alias_key, reason)
SELECT id, 'fotmob', 'Sporting CP', 'sporting cp',
       'FotMob abbreviates Sporting Clube de Portugal to Sporting CP'
FROM teams
WHERE name = 'Sporting Clube de Portugal'
ON CONFLICT (alias_key, provider) DO UPDATE SET reason = EXCLUDED.reason;
