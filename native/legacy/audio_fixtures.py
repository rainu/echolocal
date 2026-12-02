#!/usr/bin/env python3
"""Generate original synthetic audio fixtures; no reference downloads required."""
import argparse, hashlib, json, pathlib, subprocess
p=argparse.ArgumentParser()
p.add_argument("out",type=pathlib.Path)
p.add_argument("--seconds",type=float,default=2)
a=p.parse_args()
a.out.mkdir(parents=True,exist_ok=True)
formats={
 "mp3":["-c:a","libmp3lame","-b:a","128k"],
 "mp2":["-c:a","mp2","-f","mp2"],
 "aac":["-c:a","aac","-f","adts"],
 "flac":["-c:a","flac"],
 "ogg":["-c:a","libvorbis"],
 "opus":["-c:a","libopus"],
 "wma":["-c:a","wmav2","-f","asf"],
 "wav":["-c:a","pcm_s16le"],
 "aiff":["-c:a","pcm_s16be"],
 "m4a":["-c:a","aac","-movflags","+faststart"],
 "alac.m4a":["-c:a","alac","-movflags","+faststart"],
 "ac3":["-c:a","ac3"],
 "eac3":["-c:a","eac3"],
 "mulaw.wav":["-c:a","pcm_mulaw"],
 "adpcm.wav":["-c:a","adpcm_ima_wav"],
 "24bit.wav":["-c:a","pcm_s24le"],
}
manifest=[]
for ext,options in formats.items():
 f=a.out/("tone."+ext)
 subprocess.run(["ffmpeg","-v","error","-y","-f","lavfi","-i",
  "sine=frequency=440:sample_rate=44100","-t",str(a.seconds),"-ac","2",*options,str(f)],check=True)
 info=json.loads(subprocess.check_output(["ffprobe","-v","error","-show_streams","-of","json",str(f)]))
 manifest.append({"file":f.name,"sha256":hashlib.sha256(f.read_bytes()).hexdigest(),
  "bytes":f.stat().st_size,"streams":info["streams"]})
(a.out/"manifest.json").write_text(json.dumps(manifest,indent=2)+"\n")
print(len(manifest),"fixtures generated")
