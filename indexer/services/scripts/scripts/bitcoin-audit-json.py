#!/usr/bin/env python3
"""Read-only exact Bitcoin CLI JSON adapter for isolated audit tools."""
import argparse, decimal, json, subprocess, sys

def exact_json(raw):
    return json.loads(raw, parse_float=decimal.Decimal)

def canonical(value):
    if isinstance(value, bool) or value is None: return value
    if isinstance(value, decimal.Decimal):
        if not value.is_finite(): raise ValueError("non-finite amount")
        return format(value, "f")
    if isinstance(value, int): return str(value)
    if isinstance(value, list): return [canonical(v) for v in value]
    if isinstance(value, dict): return {k:canonical(v) for k,v in value.items()}
    return value

def main():
    p=argparse.ArgumentParser();p.add_argument('--core-cli');p.add_argument('--datadir');p.add_argument('--hash');p.add_argument('--stdin',action='store_true');a=p.parse_args()
    if a.stdin: raw=sys.stdin.read(134217729)
    else:
        if not a.core_cli or not a.datadir or not a.hash or len(a.hash)!=64: raise ValueError('explicit CLI, datadir and hash required')
        raw=subprocess.check_output([a.core_cli,'-regtest','-datadir='+a.datadir,'getblock',a.hash,'2'],text=True,timeout=5)
    if len(raw)>134217728: raise ValueError('JSON budget')
    print(json.dumps(canonical(exact_json(raw)),separators=(',',':'),allow_nan=False))
if __name__=='__main__':
    try: main()
    except Exception as error: print(type(error).__name__+': '+str(error),file=sys.stderr);sys.exit(2)
