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
local retry = {} -- path -> "queued" | "loading"

mp.add_hook("on_load", 5, function(hook)
    local path = mp.get_property("path", "")
    if retry[path] ~= "queued" then return end
    retry[path] = "loading"
    local pos = mp.get_property_number("playlist-pos", 0)
    if pos > 0 and mp.get_property(("playlist/%d/filename"):format(pos - 1)) == path then
        mp.commandv("playlist-remove", tostring(pos - 1))
    end
    hook:defer()
    mp.add_timeout(3, function() hook:cont() end)
end)

mp.add_hook("on_load", 15, function(hook)
    local raw = mp.get_property("user-data/mpv/ytdl/json-subprocess-result")
    if not raw then return end
    local res = utils.parse_json(raw)
    -- ytdl_hook (on_load 10) just set it for this file, so a failure is this file's
    if res and res.status ~= 0 then
        local path = mp.get_property("path", "")
        if not retry[path] then
            retry[path] = "queued"
            mp.msg.info("yt-dlp failed, trying once more: " .. path)
            mp.commandv("loadfile", path, "insert-next")
            return
        end
        retry[path] = nil
        fails = fails + 1
        mp.set_property_native("user-data/gooseneck/fail",
            {seq = fails, path = path, stderr = res.stderr or ""})
        return
    end
    retry[mp.get_property("path", "")] = nil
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
