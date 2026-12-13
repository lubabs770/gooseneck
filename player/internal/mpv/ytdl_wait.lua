-- Backport of mpv PR #18193 (unreleased as of mpv 0.41): YouTube rejects a
-- stream URL (403) until the time yt-dlp reports as `available_at`, so wait
-- for it before mpv opens the stream. Runs after ytdl_hook's on_load (10) and
-- before its playlist hook (20). Harmless once mpv waits itself: by then the
-- time has passed.
--
-- It also records a yt-dlp failure for this file in user-data/gooseneck/fail
-- ({seq, path, stderr}), so gooseneck can tell the user and log the details.
--
-- A song yt-dlp can't open is tried once more, 3 s later (YouTube's refusals
-- are often momentary): a copy goes in right after it, and when that copy
-- loads, the failed entry is dropped from the queue. If the retry fails too,
-- the failure is recorded and mpv goes on to the next song.
local utils = require 'mp.utils'
local fails = 0
-- the one retry in flight: {path, failed = entry id, copy = entry id, started}
local pending

local function entry_id(pos)
    return mp.get_property_number(("playlist/%d/id"):format(pos or mp.get_property_number("playlist-pos", -1)))
end

local function report(path, stderr)
    fails = fails + 1
    mp.set_property_native("user-data/gooseneck/fail", {seq = fails, path = path, stderr = stderr or ""})
end

mp.add_hook("on_load", 5, function(hook)
    if not pending then return end
    if entry_id() ~= pending.copy or pending.started then
        pending = nil -- he moved on (skip, new queue): forget the retry
        return
    end
    pending.started = true
    for i = 0, mp.get_property_number("playlist-count", 0) - 1 do
        if entry_id(i) == pending.failed then
            mp.commandv("playlist-remove", tostring(i))
            break
        end
    end
    hook:defer()
    mp.add_timeout(3, function() hook:cont() end)
end)

mp.add_hook("on_load", 15, function(hook)
    local raw = mp.get_property("user-data/mpv/ytdl/json-subprocess-result")
    if not raw then return end
    local res = utils.parse_json(raw)
    -- ytdl_hook (on_load 10) just set it for this file, so a failure is this file's
    -- (only for web addresses: a local file after a failed song sees the old result)
    if res and res.status ~= 0 and mp.get_property("path", ""):find("^%a+://") then
        local path = mp.get_property("path", "")
        if pending and pending.started and entry_id() == pending.copy then
            pending = nil -- the retry failed too
            report(path, res.stderr)
            return
        end
        -- insert-next needs mpv 0.38; without it, report now
        local r = mp.command_native({"loadfile", path, "insert-next"})
        if not (r and r.playlist_entry_id) then
            report(path, res.stderr)
            return
        end
        mp.msg.info("yt-dlp failed, trying once more: " .. path)
        pending = {path = path, failed = entry_id(), copy = r.playlist_entry_id}
        return
    end
    pending = nil -- it loaded
    local json = res and res.stdout and utils.parse_json(res.stdout)
    -- the property outlives its track: only trust it for the file loading now
    if not json or not json.id or not mp.get_property("path", ""):find(json.id, 1, true) then return end
    local at = 0
    for _, f in ipairs(json.requested_formats or {json}) do
        if type(f.available_at) == "number" then at = math.max(at, f.available_at) end
    end
    local wait = at - os.time()
    if wait > 0 then
        mp.msg.info(("waiting %ds for YouTube to release the stream"):format(wait))
        hook:defer()
        mp.add_timeout(wait + 0.5, function() hook:cont() end)
    end
end)
