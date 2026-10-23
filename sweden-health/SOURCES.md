# Sources

Every external resource this project searches, reads, fetches or ingests is logged here.

- Per source: one row in the table below, kept current.
- Per fetched document: one line in `manifest.jsonl` (url, fetched_at, sha256, knowledge_id), written by `fetch.py` and `ingest.py`.
- Per HTTP request made by `fetch.py` (robots.txt, sitemaps, documents): one line in `access-log.jsonl`.
- Manual research visits: appended to the access log at the bottom of this file, dated.

Decisions (user, 2026-10-03):
- Audience: vårdpersonal (clinicians).
- Round 1 also fetches `ask` sources for local, non-commercial testing only; anything public is fine. The corpus stays in gitignored `corpus/` and is not shared.
- Still not fetched: FASS (terms ban crawling and AI use, and its SmPC text duplicates Läkemedelsverket's) and robots.txt-disallowed paths.

## Round 1 (fetched 2026-10-03)

```
riksdagen-sfs                  9   laws, see sources.yaml
socialstyrelsen-foreskrifter  76   all consolidated föreskrifter
vardpersonal-1177            444   kliniska kunskapsstöd + vårdförlopp (default profession view)
folkhalsomyndigheten         271   vaccinationer + smittsam sjukdom, minus annual reports
lakemedelsverket-smpc        152   one Swedish SmPC per substance in sources.yaml
total                        952   21 MB
```

Not in the Läkemedelsverket index (EU centrally authorised or no Swedish SmPC listed): semaglutid, insulin glargin/aspart/degludek, cefalexin, oseltamivir, oxazepam, denosumab, tamsulosin. EMA's EPAR pages carry Swedish SmPCs for the central ones; candidate for round 2.

## Before launch

- Läkemedelsboken (user, 2026-10-22): get written permission, then ingest its HTML chapters (robots disallows the PDFs). Likely the largest gap for drug-therapy questions: the KB has only 152 SmPCs and no treatment chapters.
- Round 1's `ask` sources already in the KB (1177 för vårdpersonal, Folkhälsomyndigheten if the use is commercial) are cleared for local testing only and need the same permission.

## Legal baseline

Reading of published terms on 2026-10-03, not legal advice.

- No copyright on laws, föreskrifter (incl. HSLF-FS) and authority decisions: upphovsrättslagen 9 § ([SFS 1960:729](https://www.riksdagen.se/sv/dokument-och-lagar/dokument/svensk-forfattningssamling/lag-1960729-om-upphovsratt-till-litterara-och_sfs-1960-729/)).
- Everything else is copyrighted. The text-and-data-mining exception (15 a §) only allows copies kept as long as necessary, so a long-lived RAG index of full texts needs permission.

## Sources

Status: `ok` = may ingest now, `ask` = needs written permission first, `no` = do not crawl, `skip` = not useful. `round 1` marks sources fetched for local testing (see decisions above).

| Source | Covers | Reuse basis | robots / bulk access | Size | Status | Ingested |
|---|---|---|---|---|---|---|
| Riksdagen SFS | HSL 2017:30, PL 2014:821, Patientsäkerhetslag 2010:659, Patientdatalag 2008:355, Läkemedelslag 2015:315 | 9 § public domain; open data, credit source ([villkor](https://www.riksdagen.se/sv/dokument-och-lagar/riksdagens-oppna-data/anvandarstod/anvandningsvillkor/)) | API `https://data.riksdagen.se/dokument/sfs-YYYY-N.text`; riksdagen.se crawl-delay 1 | 9 laws | ok, round 1 | 0 |
| Socialstyrelsen föreskrifter | 77 consolidated HSLF-FS / SOSFS | 9 § public domain | robots blocks `/_api/`, `/sok/`, `*.xml` (incl. its sitemap); start from [konsoliderade föreskrifter](https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/) | 76 pages | ok, round 1 | 0 |
| Socialstyrelsen nationella riktlinjer | National clinical guidelines | normal copyright, no editing, no commercial use without permission ([om webbplatsen](https://www.socialstyrelsen.se/om-socialstyrelsen/om-webbplatsen/)) | same robots as above; [entry](https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/nationella-riktlinjer/) | HTML+PDF | ask | 0 |
| Läkemedelsverket open data | SmPC + patient leaflets | CC BY 4.0, credit Läkemedelsverket ([öppna data](https://www.lakemedelsverket.se/sv/om-webbplatsen/oppna-data)) | [XML index](https://docetp.mpa.se/LMF/Reports/Lakemedelsfakta%20produktdokument-1.1.xml), PDFs on docetp.mpa.se (no robots.txt) | 13,027 SmPC | ok, round 1 (152) | 0 |
| Läkemedelsverket behandlingsrekommendationer | Treatment recommendations | no reuse terms stated | robots disallows `/*.pdf$` | PDF | no (robots) | 0 |
| 1177 för vårdpersonal | National kliniska kunskapsstöd, vårdförlopp, vårdprogram | no reuse terms found ([om](https://vardpersonal.1177.se/om-1177-for-vardpersonal/om-webbplatsen/)) | permissive robots; [API for regions](https://vardpersonal.1177.se/om-1177-for-vardpersonal/anslutning-via-api/) | 523 URLs | ask (Inera), round 1 (444); rate-limits at 1 req/s (429) | 0 |
| RCC Kunskapsbanken | National cancer vårdprogram, SVF, regimbibliotek | no reuse terms found ([om](https://kunskapsbanken.cancercentrum.se/om-kunskapsbanken/)) | `Allow: /`; sitemap uses relative paths | ~4,000 entries | ask (RCC) | 0 |
| Folkhälsomyndigheten | Smittskydd, vaccinationsprogram | quote freely, no commercial use ([om](https://www.folkhalsomyndigheten.se/om-folkhalsomyndigheten/om-webbplatsen/)) | permissive robots; [sitemap](https://www.folkhalsomyndigheten.se/sitemap.xml) | ~459 relevant | ask if commercial, round 1 (271) | 0 |
| Läkemedelsboken | Drug-therapy chapters | citation template only ([om](https://lakemedelsboken.se/om-lakemedelsboken/)) | robots disallows `/*.pdf$`; [sitemap](https://lakemedelsboken.se/sitemap.xml) | 1,443 URLs | ask, before launch (see above) | 0 |
| Janusinfo / Kloka listan | Region Stockholm drug recommendations | Region Stockholm copyright, quotes only ([policy](https://janusinfo.se/omoss/janusinfopolicy.4.7e3d365215ec82458644fca0.html)) | permissive robots | 5,169 URLs | ask | 0 |
| SBU | HTA evidence reports | no republishing, commercial use needs permission ([om](https://www.sbu.se/sv/kontakt2/om-webbplatsen/)) | no sitemap | HTML+PDF | ask | 0 |
| Viss.nu | Stockholm primary care kunskapsstöd | short quotes only, no commercial use ([om](https://viss.nu/om-viss)) | permissive robots | 1,192 URLs | ask | 0 |
| Vårdhandboken | Nursing procedures | may not use whole texts ([användning](https://www.vardhandboken.se/om/om-vardhandboken/anvanda-vara-varumarken/)) | permissive robots | 1,175 URLs | ask | 0 |
| FASS vårdpersonal | SmPC / FASS texts | terms ban crawling and AI use, updated 2026-09-23 ([terms](https://fass.se/portal-document/terms-of-use)) | API by agreement only (fass@lif.se) | | no | 0 |
| kunskapsstyrningvard.se | About the kunskapsstyrning system, not the content | linking policy only | | | skip | 0 |
| 1177.se (patient) | Patient information | short quotes only ([om](https://www.1177.se/om-1177/1177.se/om-1177.se/)) | API for regions only | | skip (audience) | 0 |

Crawl rules for every `ok` source: one connection per host, at most 1 request/s, User-Agent with a contact email, obey robots.txt, refresh via sitemap `lastmod`.

## Access log

### 2026-10-03, source research (web agent; robots.txt, sitemaps and terms pages only, no content stored)

```
https://www.1177.se/robots.txt
https://www.socialstyrelsen.se/robots.txt
https://www.folkhalsomyndigheten.se/robots.txt
https://www.lakemedelsverket.se/robots.txt
https://www.fass.se/robots.txt
https://www.janusinfo.se/robots.txt
https://www.sbu.se/robots.txt
https://www.riksdagen.se/robots.txt
https://data.riksdagen.se/robots.txt
https://www.forsakringskassan.se/robots.txt
https://www.ivo.se/robots.txt
https://www.vardgivarguiden.se/robots.txt
https://vardgivarguiden.se/robots.txt
https://www.tlv.se/robots.txt
https://www.regionstockholm.se/robots.txt
https://www.vgregion.se/robots.txt
https://www.skane.se/robots.txt
https://docetp.mpa.se/robots.txt
https://www.kunskapsstyrningvard.se/robots.txt
https://kunskapsbanken.cancercentrum.se/robots.txt
https://www.cancercentrum.se/robots.txt
https://www.vardhandboken.se/robots.txt
https://www.lakemedelsboken.se/robots.txt
https://lakemedelsboken.se/robots.txt
https://www.viss.nu/robots.txt
https://vardpersonal.1177.se/robots.txt
https://klokalistan.se/robots.txt
https://www.1177.se/sitemap.xml
https://www.1177.se/00sitemap.xml
https://www.1177.se/01sitemap.xml
https://www.1177.se/03sitemap.xml
https://www.1177.se/04sitemap.xml
https://www.1177.se/05sitemap.xml
https://www.1177.se/06sitemap.xml
https://www.1177.se/07sitemap.xml
https://www.1177.se/08sitemap.xml
https://www.1177.se/09sitemap.xml
https://www.1177.se/10sitemap.xml
https://www.1177.se/12sitemap.xml
https://www.1177.se/13sitemap.xml
https://www.1177.se/14sitemap.xml
https://www.1177.se/17sitemap.xml
https://www.1177.se/18sitemap.xml
https://www.1177.se/19sitemap.xml
https://www.1177.se/20sitemap.xml
https://www.1177.se/21sitemap.xml
https://www.1177.se/22sitemap.xml
https://www.1177.se/23sitemap.xml
https://www.1177.se/24sitemap.xml
https://www.1177.se/25sitemap.xml
https://www.socialstyrelsen.se/sitemap.xml
https://www.folkhalsomyndigheten.se/sitemap.xml
https://www.forsakringskassan.se/sitemap.xml
https://www.forsakringskassan.se/sitemap1.xml.gz
https://www.ivo.se/sitemap.xml
https://vardgivarguiden.se/sitemap.xml
https://www.lakemedelsverket.se/sitemap_idx.xml
https://www.lakemedelsverket.se/sv/svsitemap.xml
https://www.lakemedelsverket.se/en/ensitemap.xml
https://janusinfo.se/sitemapindex.xml
https://janusinfo.se/sitemap1.xml.gz
https://www.tlv.se/sitemapindex.xml
https://kunskapsbanken.cancercentrum.se/sitemap.xml
https://www.vardhandboken.se/sitemap.xml
https://www.vardhandboken.se/pagessitemap.xml
https://lakemedelsboken.se/sitemap.xml
https://viss.nu/sitemapindex.xml
https://viss.nu/sitemap1.xml.gz
https://vardpersonal.1177.se/sitemap.xml
https://fass.se/sitemap_index.xml
https://www.sbu.se/sitemap.xml
https://www.1177.se/om-1177/1177.se/om-1177.se/
https://www.1177.se/om-1177/1177.se/intresseanmalan-for-en-api-nyckel/
https://www.1177.se/en/
https://www.1177.se/Stockholm/sa-fungerar-varden/kostnader-och-ersattningar/patientavgifter-i-stockholms-lan/
https://www.fass.se/LIF/footer/aboutfass
https://fass.se/portal-document/terms-of-use
https://lif.se/globalassets/pdf/fass/fass-api-202406.pdf
https://www.lakemedelsverket.se/sv/om-webbplatsen
https://www.lakemedelsverket.se/sv/om-webbplatsen/oppna-data
https://www.lakemedelsverket.se/sv/om-webbplatsen/oppna-data/produktdokument-for-lakemedel-som-oppen-data
https://docetp.mpa.se/LMF/Reports/Lakemedelsfakta%20produktdokument-1.1.xml
https://www.lakemedelsverket.se/sv/behandling-och-forskrivning/behandlingsrekommendationer
https://www.lakemedelsverket.se/globalassets/dokument/behandling-och-forskrivning/behandlingsrekommendationer/behandlingsrekommendation/behandlingsrekommendation-hud-och-mjukdelsinfektion.pdf
https://lakemedelsboken.se/
https://lakemedelsboken.se/om-lakemedelsboken/
https://www.socialstyrelsen.se/om-socialstyrelsen/om-webbplatsen/
https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/
https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/
https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/nationella-riktlinjer/
https://www.riksdagen.se/sv/dokument-och-lagar/dokument/svensk-forfattningssamling/lag-1960729-om-upphovsratt-till-litterara-och_sfs-1960-729/
https://www.riksdagen.se/sv/dokument-och-lagar/riksdagens-oppna-data/anvandarstod/anvandningsvillkor/
https://www.riksdagen.se/sv/dokument-och-lagar/riksdagens-oppna-data/dokument/
https://data.riksdagen.se/data/dokument/
https://data.riksdagen.se/dokumentlista/?doktyp=sfs&sok=2017:30&utformat=json&sz=3
https://data.riksdagen.se/dokumentlista/?doktyp=sfs&utformat=json&sz=1
https://data.riksdagen.se/dokument/sfs-2010-659.text
https://data.riksdagen.se/dokument/sfs-2008-355.text
https://data.riksdagen.se/dokument/sfs-2015-315.text
https://data.riksdagen.se/dokument/sfs-2017-30.text
https://data.riksdagen.se/dokument/sfs-2014-821.text
https://www.folkhalsomyndigheten.se/om-folkhalsomyndigheten/om-webbplatsen/
https://www.folkhalsomyndigheten.se/vara-amnesomraden/vaccinationer/
https://www.folkhalsomyndigheten.se/vara-amnesomraden/smittsamma-sjukdomar/smittsam-sjukdom/
https://www.forsakringskassan.se/om-webbplatsen
https://janusinfo.se/
https://janusinfo.se/omoss/janusinfopolicy.4.7e3d365215ec82458644fca0.html
https://janusinfo.se/klokalistan
https://klokalistan.se/
https://www.tlv.se/om-tlv/oppna-data.html
https://www.sbu.se/
https://www.sbu.se/sv/om-sbu/om-webbplatsen/
https://www.sbu.se/sv/kontakt2/om-webbplatsen/
https://www.sbu.se/sv/publikationer/
https://www.sbu.se/contentassets/e6c06e9b0d1545aaaeb3d2ef44918531/hemvard_2014-12-22.pdf
https://www.sbu.se/contentassets/cd0596130a16407dbed2f00fd483e625/bisfenol_a_-dentala_material_2015-1-20.pdf
https://www.kunskapsstyrningvard.se/
https://www.kunskapsstyrningvard.se/kunskapsstyrningvard/omwebbplatsen.44261.html
https://kunskapsbanken.cancercentrum.se/
https://kunskapsbanken.cancercentrum.se/om-kunskapsbanken/
https://kunskapsbanken.cancercentrum.se/vardprogram/
https://viss.nu/
https://viss.nu/om-viss
https://www.vardhandboken.se/
https://www.vardhandboken.se/om/om-vardhandboken/
https://www.vardhandboken.se/om/om-vardhandboken/anvanda-vara-varumarken/
https://vardpersonal.1177.se/kunskapsstod/
https://vardpersonal.1177.se/om-1177-for-vardpersonal/om-webbplatsen/
https://vardpersonal.1177.se/om-1177-for-vardpersonal/anslutning-via-api/
https://inera.atlassian.net/wiki/spaces/OINKK/pages/3130228962/API+f+r+1177+f+r+V+rdpersonal
```

### 2026-10-03, page-structure probes (main session, curl; copies kept only in /tmp)

```
https://vardpersonal.1177.se/sitemap.xml
https://vardpersonal.1177.se/kunskapsstod/kliniska-kunskapsstod/tandvardens-lakemedel---blodningsrisk/
https://vardpersonal.1177.se/kunskapsstod/kliniska-kunskapsstod/hjartsvikt/
https://www.folkhalsomyndigheten.se/sitemap.xml
https://www.folkhalsomyndigheten.se/vara-amnesomraden/vaccinationer/vaccinationer-a-o/kikhosta/   (404)
https://www.socialstyrelsen.se/robots.txt
https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/
https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/19995-om-allmantjanstgoring-for-lakare/
https://docetp.mpa.se/LMF/Reports/Lakemedelsfakta%20produktdokument-1.1.xml
https://data.riksdagen.se/dokument/sfs-2017-30.html
```

From here on, every request made by `fetch.py` is in `access-log.jsonl` (993 rows after round 1).

## Other test material (not Swedish healthcare)

- 2026-10-03: `/Users/xig/Desktop/AI/文本/少年歌行.txt` (周木楠《少年歌行》, user's local copy, copyrighted). User asked to use it for a Chinese test KB `少年歌行 (中文测试)` = `2aecccb5-a9e9-472a-bfeb-406ccf809ec9`. Split into 97 chapter files under `zh-novel/corpus/` (gitignored); processed only by the local models; never commit or publish.
