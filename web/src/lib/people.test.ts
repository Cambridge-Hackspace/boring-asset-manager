import { describe, expect, it } from 'vitest';
import { actorName, choiceNames, displayName, personName } from './people';

describe('displayName', () => {
  it('prefers the name, falling back to the email', () => {
    expect(displayName({ name: 'Ada Lovelace', email: 'ada@hackspace.org' })).toBe('Ada Lovelace');
    expect(displayName({ name: '', email: 'ada@hackspace.org' })).toBe('ada@hackspace.org');
    expect(displayName({ email: 'ada@hackspace.org' })).toBe('ada@hackspace.org');
  });
});

describe('personName', () => {
  it('never falls back to an email', () => {
    expect(personName({ name: ' Ada Lovelace ' })).toBe('Ada Lovelace');
    expect(personName({ name: '' })).toBe('未命名用户');
    expect(personName({})).toBe('未命名用户');
  });
});

describe('actorName', () => {
  it('names API tokens as such, and people by name', () => {
    expect(actorName({ name: 'Dashboard', token: true })).toBe('API 令牌 “Dashboard”');
    // A machine's kiosk job is a token of its name: it is said to be the kiosk.
    expect(actorName({ name: 'wood-shop', token: true, machine: true })).toBe('自助机 “wood-shop”');
    expect(actorName({ id: 't1', name: 'wood-shop', token: true, machine: true, via: 'flow “Leave something”' }, 't1')).toBe('自助机 “wood-shop”，经由 flow “Leave something”');
    expect(actorName({ name: 'Ada' })).toBe('Ada');
    expect(actorName({ name: 'Ada', via: 'Claude Desktop' })).toBe('Ada，经由 Claude Desktop');
    expect(actorName({ id: 'u1', name: 'Ada', via: 'MCP' }, 'u1')).toBe('你，经由 MCP');
    expect(actorName({ name: 'Front desk', token: true, via: 'Claude Code' })).toBe('API 令牌 “Front desk”，经由 Claude Code');
    expect(actorName({})).toBe('未命名用户');
  });

  it('names incoming hooks as such, and the flow they ran', () => {
    expect(actorName({ id: 'h1', name: 'Scale', incoming: true })).toBe('传入钩子 “Scale”');
    expect(actorName({ id: 'h1', name: 'Form', incoming: true, via: 'flow “Leave something”' }, 'h1')).toBe('传入钩子 “Form”，经由 flow “Leave something”');
  });
});

describe('choiceNames', () => {
  it('adds the email only where two people share a name', () => {
    const names = choiceNames([
      { id: '1', name: 'Ada', email: 'ada@a.org' },
      { id: '2', name: 'Sam', email: 'sam@a.org' },
      { id: '3', name: 'Sam', email: 'sam@b.org' },
    ]);
    expect([...names.values()]).toEqual(['Ada', 'Sam (sam@a.org)', 'Sam (sam@b.org)']);
  });
});

describe('actorName, for the signed-in user', () => {
  it('says "you" for what they did, and names others as before', () => {
    expect(actorName({ id: 'u1', name: '' }, 'u1')).toBe('你');
    expect(actorName({ id: 'u2', name: '' }, 'u1')).toBe('未命名用户');
    expect(actorName({ id: 'u1', name: 'Kiosk', token: true }, 'u1')).toBe('API 令牌 “Kiosk”');
  });
});
