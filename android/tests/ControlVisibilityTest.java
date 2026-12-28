package app.starmic.tv;

public final class ControlVisibilityTest {
    public static void main(String[] args) {
        ControlVisibility ui = new ControlVisibility();
        ui.update(false, "", "", 300);
        assert ui.opacity(10000)==1;
        ui.update(true, "one", "a", 10000);
        ui.update(true, "one", "a", 12500);
        assert ui.opacity(14500)==1;
        assert ui.opacity(14900)>0 && ui.opacity(14900)<1;
        assert ui.opacity(15000)==0;
        assert ui.wake(15400);
        assert ui.opacity(15400)==0 && ui.animating(15400);
        float mid=ui.opacity(15500);
        assert mid>0 && mid<1;
        assert !ui.wake(15500);
        assert mid==ui.opacity(15500);
        assert ui.opacity(15600)==1 && !ui.animating(15600);
        assert ControlVisibility.songLift(true,1)==0;
        assert ControlVisibility.songLift(false,1)==0;
        assert 218-ControlVisibility.songLift(true,0)==120;
        assert 211-ControlVisibility.songLift(true,0)==113;
        assert 254-ControlVisibility.songLift(false,0)==122;
        assert 249-ControlVisibility.songLift(false,0)==117;
        assert ui.opacity(20499)>0;
        assert ui.opacity(20500)==0;
        ui.update(false,"one","a",20800);
        assert ui.opacity(20800)==0 && ui.animating(20800);
        ui.update(false,"one","a",20845);
        assert ui.opacity(20845)>0 && ui.opacity(20845)<1;
        assert ui.opacity(21000)==1 && !ui.animating(21000);
        assert ui.opacity(35000)==1;
        ui.update(true,"one","a",36000);
        assert ui.opacity(41000)==0;
        ui.update(true,"two","b",42000);
        assert ui.opacity(42000)==1;
        ui.update(true,"two","c",48000);
        assert ui.opacity(51000)==1;
        System.out.println("Controls timeout, wake, pause, item and playback-instance transitions passed.");
    }
}
