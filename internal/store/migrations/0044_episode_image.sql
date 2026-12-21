-- image_url is the address of the episode's own image, or '' when its feed gives none. A private
-- podcast's episodes keep none, since the address may carry the feed's token.
--
-- The validators are cleared so the next refresh reads every feed whole and finds the images.
ALTER TABLE episodes ADD COLUMN image_url TEXT NOT NULL DEFAULT '';
UPDATE podcasts SET etag = '', last_modified = '';
